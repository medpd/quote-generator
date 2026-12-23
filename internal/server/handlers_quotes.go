package server

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
)

func (app *Application) saveQuoteHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	if !requirePost(w, r, "/") {
		return
	}

	quoteName := strings.TrimSpace(r.FormValue("quote_name"))
	if quoteName == "" {
		quoteName = loc.Tf("quotes.default_name", loc.DateTime(time.Now()))
	}

	dbRecords, err := app.store.GetAll(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to get records for saving quote", slog.Any("error", err))
		http.Error(w, "Error getting records", http.StatusInternalServerError)
		return
	}

	if len(dbRecords) == 0 {
		redirectFlash(w, r, "error", "/new", loc.T("quotes.error_empty_draft"))
		return
	}

	var selectedClient *model.Client
	if rawClientID := strings.TrimSpace(r.FormValue("client_id")); rawClientID != "" {
		if cid, convErr := strconv.Atoi(rawClientID); convErr == nil && cid > 0 {
			if c, getErr := app.store.GetClient(ctx, user.ID, cid); getErr == nil {
				selectedClient = c
			}
		}
	}

	clientSnap := readQuoteClientSnapshotForm(r)
	if selectedClient != nil {
		if clientSnap.CompanyName == "" &&
			clientSnap.Address == "" &&
			clientSnap.VatID == "" &&
			clientSnap.ContactName == "" &&
			clientSnap.Email == "" &&
			clientSnap.Phone == "" {
			clientSnap = selectedClient.Snapshot()
		} else {
			cid := selectedClient.ID
			clientSnap.ClientID = &cid
			if clientSnap.CompanyName == "" {
				clientSnap.CompanyName = selectedClient.CompanyName
			}
		}
	} else if r.FormValue("save_client") == "on" && clientSnap.CompanyName != "" {
		newClient := model.Client{
			CompanyName: clientSnap.CompanyName,
			Address:     clientSnap.Address,
			VatID:       clientSnap.VatID,
			ContactName: clientSnap.ContactName,
			Email:       clientSnap.Email,
			Phone:       clientSnap.Phone,
		}
		if newClientID, createErr := app.store.CreateClient(ctx, user.ID, newClient); createErr != nil {
			app.logger.WarnContext(ctx, "Failed to save client from quote editor", slog.Any("error", createErr))
		} else {
			cid := int(newClientID)
			clientSnap.ClientID = &cid
			if err := app.store.LogActivity(ctx, user.ID, model.ActionCreateClient, newClient.CompanyName); err != nil {
				app.logger.WarnContext(ctx, "activity log failed", "err", err)
			}
		}
	}
	if clientSnap.CompanyName == "" {
		clientSnap.CompanyName = loc.T("common.na")
	}

	vatRatePct := app.activeDraftVATRate(ctx, user.ID)
	if rawVAT := strings.TrimSpace(r.FormValue("vat_rate")); rawVAT != "" {
		parsedVAT, parseErr := model.ParseVATRate(rawVAT)
		if parseErr != nil {
			redirectFlash(w, r, "error", "/new", localizeVATError(loc, parseErr))
			return
		}
		vatRatePct = parsedVAT
	}

	_, totals := model.DBRecordsToDisplayRecords(ctx, app.logger, dbRecords, vatRatePct)

	// If saving without changing the name of the loaded quote (or matching an existing
	// quote with the exact same name), save as a new version under the same quote ID.
	var targetQuoteID int
	var isSharedTarget bool
	if draftMeta, err := app.store.GetDraftMeta(ctx, user.ID); err == nil && draftMeta != nil {
		if draftMeta.SourceQuoteID > 0 && strings.TrimSpace(draftMeta.QuoteName) == quoteName {
			targetQuoteID = draftMeta.SourceQuoteID
			isSharedTarget = draftMeta.IsSharedSource
		}
	}
	if targetQuoteID == 0 {
		existing, err := app.store.FindQuoteByName(ctx, user.ID, quoteName)
		if err != nil {
			app.logger.ErrorContext(ctx, "Failed to check existing quote by name", slog.Any("error", err))
			http.Error(w, "Error saving quote", http.StatusInternalServerError)
			return
		}
		if existing != nil {
			targetQuoteID = existing.ID
		}
	}

	saveInput := store.QuoteSaveInput{
		UserID:      user.ID,
		Name:        quoteName,
		Client:      clientSnap,
		VATRate:     vatRatePct,
		TotalValue:  totals.SumTotalValueWithMarkup,
		TotalVAT:    totals.SumTotalValueWithVAT,
		TotalMarkup: totals.SumTotalMarkup,
		Items:       dbRecords,
	}

	if targetQuoteID > 0 {
		newVersion, err := app.store.SaveNewQuoteVersionTx(ctx, targetQuoteID, saveInput)
		if err == nil {
			if err := app.store.LogActivity(ctx, user.ID, model.ActionSaveVersion, fmt.Sprintf("%s (v%d)", quoteName, newVersion)); err != nil {
				app.logger.WarnContext(ctx, "activity log failed", "err", err)
			}
			app.logger.InfoContext(ctx, "Quote version saved successfully", slog.Int("quoteID", targetQuoteID), slog.Int("version", newVersion), slog.String("name", quoteName))
			redirectTarget := "/quotes"
			if isSharedTarget {
				redirectTarget = "/quotes?scope=shared"
			}
			redirectFlash(w, r, "message", redirectTarget, loc.Tf("quotes.saved_version", targetQuoteID, newVersion))
			return
		}
		if errors.Is(err, store.ErrQuoteReadOnly) {
			redirectFlash(w, r, "error", "/new", loc.T("quotes.error_shared_edit_revoked"))
			return
		}
		if errors.Is(err, store.ErrQuoteArchived) {
			redirectFlash(w, r, "error", "/new", loc.T("quotes.error_archived_same_name"))
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			app.logger.ErrorContext(ctx, "Failed to save new quote version", slog.Int("quoteID", targetQuoteID), slog.Any("error", err))
			http.Error(w, "Error saving quote", http.StatusInternalServerError)
			return
		}
		// Source quote no longer exists — fall through to creating a new quote.
	}

	var quoteID int64
	for attempt := 0; attempt < store.MaxQuoteNumberAttempts; attempt++ {
		saveInput.QuoteNumber = model.GenerateQuoteNumber(user.ID, app.loc)
		quoteID, err = app.store.SaveQuoteFromDraftTx(ctx, saveInput)
		if err == nil {
			break
		}
		if !store.IsUniqueConstraintErr(err) {
			break
		}
	}
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to create quote record", slog.Any("error", err))
		http.Error(w, "Error saving quote", http.StatusInternalServerError)
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionSaveQuote, quoteName); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Quote saved successfully", slog.Int64("quoteID", quoteID), slog.String("name", quoteName))
	http.Redirect(w, r, "/quotes", http.StatusSeeOther)
}

func (app *Application) quotesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	ownedQuotes, err := app.store.GetAllQuotes(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch quotes", slog.Any("error", err))
		http.Error(w, "Error fetching quotes", http.StatusInternalServerError)
		return
	}

	sharedQuotes, err := app.store.GetSharedQuotesWithUser(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch shared quotes", slog.Any("error", err))
		http.Error(w, "Error fetching shared quotes", http.StatusInternalServerError)
		return
	}

	scope := "owned"
	if r.URL.Query().Get("scope") == "shared" {
		scope = "shared"
	}

	statusFilter := r.URL.Query().Get("status")
	if !model.IsValidQuoteStatus(statusFilter) {
		statusFilter = ""
	}

	var clientFilter *model.Client
	if scope != "shared" {
		if rawClientID := strings.TrimSpace(r.URL.Query().Get("client_id")); rawClientID != "" {
			if cid, convErr := strconv.Atoi(rawClientID); convErr == nil && cid > 0 {
				if c, getErr := app.store.GetClient(ctx, user.ID, cid); getErr == nil {
					clientFilter = c
				}
			}
		}
	}

	var countAll, countActive, countWon, countArchived int
	filteredOwned := make([]model.Quote, 0, len(ownedQuotes))
	filteredShared := make([]model.SharedQuote, 0, len(sharedQuotes))

	if scope == "shared" {
		countAll = len(sharedQuotes)
		for _, sq := range sharedQuotes {
			switch sq.Status {
			case model.QuoteStatusWon:
				countWon++
			case model.QuoteStatusArchived:
				countArchived++
			default:
				countActive++
			}
			if statusFilter == "" || sq.Status == statusFilter {
				filteredShared = append(filteredShared, sq)
			}
		}
	} else {
		for _, q := range ownedQuotes {
			if clientFilter != nil && (q.ClientID == nil || *q.ClientID != clientFilter.ID) {
				continue
			}
			countAll++
			switch q.Status {
			case model.QuoteStatusWon:
				countWon++
			case model.QuoteStatusArchived:
				countArchived++
			default:
				countActive++
			}
			if statusFilter == "" || q.Status == statusFilter {
				filteredOwned = append(filteredOwned, q)
			}
		}
	}

	data := QuotesPageData{
		BasePageData:  app.basePageData(r, loc, user),
		Scope:         scope,
		Quotes:        filteredOwned,
		SharedQuotes:  filteredShared,
		ClientFilter:  clientFilter,
		StatusFilter:  statusFilter,
		CountAll:      countAll,
		CountActive:   countActive,
		CountWon:      countWon,
		CountArchived: countArchived,
		CountOwned:    len(ownedQuotes),
		CountShared:   len(sharedQuotes),
		Error:         r.URL.Query().Get("error"),
		Message:       r.URL.Query().Get("message"),
	}

	app.render(w, r, "quotes.html", data)
}

func (app *Application) updateQuoteStatusHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	redirectPath := "/quotes"
	if r.FormValue("redirect_to") == "dashboard" {
		redirectPath = "/"
	} else {
		q := url.Values{}
		if r.FormValue("redirect_scope") == "shared" {
			q.Set("scope", "shared")
		} else if rawCID := strings.TrimSpace(r.FormValue("redirect_client_id")); rawCID != "" {
			if cid, err := strconv.Atoi(rawCID); err == nil && cid > 0 {
				q.Set("client_id", strconv.Itoa(cid))
			}
		}
		if filter := r.FormValue("redirect_status"); model.IsValidQuoteStatus(filter) {
			q.Set("status", filter)
		}
		if encoded := q.Encode(); encoded != "" {
			redirectPath = "/quotes?" + encoded
		}
	}

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_invalid_id"))
		return
	}

	status := r.FormValue("status")
	if !model.IsValidQuoteStatus(status) {
		redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_invalid_status"))
		return
	}

	if err := app.store.UpdateQuoteStatus(ctx, quoteID, user.ID, status); err != nil {
		if errors.Is(err, store.ErrQuoteReadOnly) {
			redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_status_readonly"))
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to update quote status", slog.Int("quoteID", quoteID), slog.String("status", status), slog.Any("error", err))
		redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_status_failed"))
		return
	}

	label := loc.StatusLabel(status)
	if err := app.store.LogActivity(ctx, user.ID, model.ActionQuoteStatus, fmt.Sprintf("ID %d → %s", quoteID, label)); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Updated quote status", slog.Int("quoteID", quoteID), slog.String("status", status))
	if redirectPath == "/" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	redirectFlash(w, r, "message", redirectPath, loc.Tf("quotes.status_updated", label))
}

func (app *Application) loadQuoteHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	redirectPath := "/quotes"
	if r.FormValue("redirect_scope") == "shared" {
		redirectPath = "/quotes?scope=shared"
	}

	if !requirePost(w, r, redirectPath) {
		return
	}

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_invalid_id"))
		return
	}

	quoteName, err := app.store.LoadQuoteToDraftTx(ctx, quoteID, user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_not_found"))
			return
		}
		if errors.Is(err, store.ErrQuoteReadOnly) {
			redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_load_readonly"))
			return
		}
		if errors.Is(err, store.ErrQuoteArchived) {
			redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_load_archived"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to load quote into draft", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", redirectPath, loc.T("quotes.error_load_failed"))
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionLoadQuote, quoteName); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Quote loaded into draft", slog.Int("quoteID", quoteID))
	http.Redirect(w, r, "/new", http.StatusSeeOther)
}

func (app *Application) deleteQuoteHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	if !requirePost(w, r, "/quotes") {
		return
	}

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_delete_id_invalid"))
		return
	}

	err = app.store.DeleteQuote(ctx, quoteID, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to delete quote", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_delete_failed"))
		return
	}

	app.logger.InfoContext(ctx, "Quote deleted", slog.Int("quoteID", quoteID))
	http.Redirect(w, r, "/quotes", http.StatusSeeOther)
}

func (app *Application) duplicateQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_invalid_id"))
		return
	}

	quote, err := app.store.GetQuote(ctx, quoteID, user.ID)
	if err != nil {
		redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_not_found"))
		return
	}

	if _, err := app.store.CopyQuote(ctx, quoteID, user.ID); err != nil {
		app.logger.ErrorContext(ctx, "Failed to duplicate quote", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/quotes", loc.T("quotes.error_duplicate_failed"))
		return
	}

	if quote.UserID != user.ID {
		redirectFlash(w, r, "message", "/quotes", loc.T("share.copied_success"))
		return
	}
	redirectFlash(w, r, "message", "/quotes", loc.T("quotes.duplicated"))
}

func (app *Application) exportQuotesCSVHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	quotes, err := app.store.GetAllQuotes(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch quotes for CSV export", slog.Any("error", err))
		http.Error(w, "Error fetching quotes", http.StatusInternalServerError)
		return
	}

	itemsByQuote, err := app.store.GetAllQuoteItemsByUser(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch quote items for CSV export", slog.Any("error", err))
		http.Error(w, "Error fetching quote items", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=quotes_export.csv")

	writer := csv.NewWriter(w)
	defer func() {
		writer.Flush()
		if err := writer.Error(); err != nil {
			app.logger.ErrorContext(ctx, "Failed to flush CSV export", slog.Any("error", err))
		}
	}()

	header := []string{
		loc.T("csv.id"), loc.T("csv.name"), loc.T("csv.quote_number"), loc.T("csv.client"), loc.T("csv.created_at"),
		loc.T("csv.total_net"), loc.T("csv.total_gross"), loc.T("csv.total_markup"),
		loc.T("csv.item_id"), loc.T("csv.item_name"), loc.T("csv.unit_net"), loc.T("csv.quantity"), loc.T("csv.markup_pct"), loc.T("csv.comments"), loc.T("csv.warranty"), loc.T("csv.status"), loc.T("csv.version"), loc.T("csv.vat_rate_pct"),
		loc.T("csv.client_vat_id"), loc.T("csv.client_address"), loc.T("csv.client_contact_name"), loc.T("csv.client_email"), loc.T("csv.client_phone"),
		loc.T("csv.description"), loc.T("csv.link"),
	}
	if err := writer.Write(header); err != nil {
		app.logger.ErrorContext(ctx, "Failed to write CSV header", slog.Any("error", err))
		return
	}

	formatStoredDecimal := func(raw string) string {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return raw
		}
		return loc.InputNumber(v)
	}

	for _, q := range quotes {
		items := itemsByQuote[q.ID]
		createdStr := loc.DateTime(q.CreatedAt)
		statusStr := loc.StatusLabel(q.Status)
		versionStr := fmt.Sprintf("v%d", q.Version)
		vatRateStr := loc.PercentValue(q.VATRate)
		if len(items) == 0 {
			row := []string{
				strconv.Itoa(q.ID), sanitizeCSVCell(q.Name), sanitizeCSVCell(q.QuoteNumber), sanitizeCSVCell(q.ClientCompanyName),
				createdStr,
				loc.InputNumber(q.TotalValue), loc.InputNumber(q.TotalValueWithVAT),
				loc.InputNumber(q.TotalMarkup),
				"", "", "", "", "", "", "", statusStr, versionStr, vatRateStr,
				sanitizeCSVCell(q.ClientVatID), sanitizeCSVCell(q.ClientAddress), sanitizeCSVCell(q.ClientContactName), sanitizeCSVCell(q.ClientEmail), sanitizeCSVCell(q.ClientPhone),
				"", "",
			}
			if err := writer.Write(row); err != nil {
				app.logger.ErrorContext(ctx, "Failed to write CSV row", slog.Int("quoteID", q.ID), slog.Any("error", err))
				return
			}
			continue
		}
		for _, item := range items {
			row := []string{
				strconv.Itoa(q.ID), sanitizeCSVCell(q.Name), sanitizeCSVCell(q.QuoteNumber), sanitizeCSVCell(q.ClientCompanyName),
				createdStr,
				loc.InputNumber(q.TotalValue), loc.InputNumber(q.TotalValueWithVAT),
				loc.InputNumber(q.TotalMarkup),
				strconv.Itoa(item.ID), sanitizeCSVCell(item.Name), formatStoredDecimal(item.Value),
				strconv.Itoa(item.Quantity), formatStoredDecimal(item.Markup), sanitizeCSVCell(item.Comments), sanitizeCSVCell(item.Gwarancja), statusStr, versionStr, vatRateStr,
				sanitizeCSVCell(q.ClientVatID), sanitizeCSVCell(q.ClientAddress), sanitizeCSVCell(q.ClientContactName), sanitizeCSVCell(q.ClientEmail), sanitizeCSVCell(q.ClientPhone),
				sanitizeCSVCell(item.Description), sanitizeCSVCell(item.Link),
			}
			if err := writer.Write(row); err != nil {
				app.logger.ErrorContext(ctx, "Failed to write CSV row", slog.Int("quoteID", q.ID), slog.Any("error", err))
				return
			}
		}
	}
}

func (app *Application) quoteVersionsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	quoteID, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || quoteID <= 0 {
		http.Error(w, "Invalid Quote ID", http.StatusBadRequest)
		return
	}

	quote, err := app.store.GetQuote(ctx, quoteID, user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Quote not found", http.StatusNotFound)
			return
		}
		app.logger.ErrorContext(ctx, "Failed to fetch quote for versions view", slog.Int("quoteID", quoteID), slog.Any("error", err))
		http.Error(w, "Could not load quote", http.StatusInternalServerError)
		return
	}

	versions, err := app.store.GetQuoteVersions(ctx, quoteID, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch quote versions", slog.Int("quoteID", quoteID), slog.Any("error", err))
		http.Error(w, "Could not load quote versions", http.StatusInternalServerError)
		return
	}

	isOwner := quote.UserID == user.ID
	var ownerEmail string
	if !isOwner {
		if owner, err := app.store.GetUserByID(ctx, quote.UserID); err == nil && owner != nil {
			ownerEmail = owner.Email
		}
	}

	data := QuoteVersionsPageData{
		BasePageData: app.basePageData(r, loc, user),
		Quote:        quote,
		Versions:     versions,
		IsOwner:      isOwner,
		OwnerEmail:   ownerEmail,
	}
	app.render(w, r, "quote_versions.html", data)
}

type loadedQuoteDoc struct {
	Quote             *model.Quote
	Items             []model.DisplayRecord
	Totals            model.Totals
	Settings          map[string]string
	DefaultValidUntil time.Time
}

func (app *Application) loadQuoteForExport(ctx context.Context, userID int, quoteIDStr, versionStr string) (*loadedQuoteDoc, int, string) {
	quoteID, err := strconv.Atoi(quoteIDStr)
	if err != nil || quoteID <= 0 {
		app.logger.ErrorContext(ctx, "Invalid Quote ID for export", slog.String("quoteIDStr", quoteIDStr), slog.Any("error", err))
		return nil, http.StatusBadRequest, "Invalid Quote ID"
	}

	quote, err := app.store.GetQuote(ctx, quoteID, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, http.StatusNotFound, "Quote not found"
		}
		app.logger.ErrorContext(ctx, "Failed to fetch quote for export", slog.Int("quoteID", quoteID), slog.Any("error", err))
		return nil, http.StatusInternalServerError, "Could not load quote details"
	}

	var dbItems []model.DBRecord
	if versionStr != "" {
		ver, verErr := strconv.Atoi(versionStr)
		if verErr != nil || ver <= 0 {
			return nil, http.StatusBadRequest, "Invalid Quote Version"
		}
		qv, vItems, vErr := app.store.GetQuoteVersionItems(ctx, quoteID, ver, userID)
		if vErr != nil {
			if errors.Is(vErr, sql.ErrNoRows) {
				return nil, http.StatusNotFound, "Quote version not found"
			}
			app.logger.ErrorContext(ctx, "Failed to fetch quote version items", slog.Int("quoteID", quoteID), slog.Int("version", ver), slog.Any("error", vErr))
			return nil, http.StatusInternalServerError, "Could not load quote version"
		}
		quoteCopy := *quote
		quoteCopy.Version = qv.Version
		quoteCopy.Name = qv.Name
		quoteCopy.ClientID = qv.ClientID
		quoteCopy.ClientCompanyName = qv.ClientCompanyName
		quoteCopy.ClientAddress = qv.ClientAddress
		quoteCopy.ClientVatID = qv.ClientVatID
		quoteCopy.ClientContactName = qv.ClientContactName
		quoteCopy.ClientEmail = qv.ClientEmail
		quoteCopy.ClientPhone = qv.ClientPhone
		quoteCopy.VATRate = qv.VATRate
		quoteCopy.CreatedAt = qv.CreatedAt
		quote = &quoteCopy
		dbItems = vItems
	} else {
		dbItems, err = app.store.GetQuoteItems(ctx, quoteID, userID)
		if err != nil {
			app.logger.ErrorContext(ctx, "Failed to fetch quote items for export", slog.Int("quoteID", quoteID), slog.Any("error", err))
			return nil, http.StatusInternalServerError, "Could not load quote items"
		}
	}

	settings, err := app.store.GetAllSettings(ctx, quote.UserID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch settings for export", slog.Any("error", err))
		settings = make(map[string]string)
	}

	displayItems, totals := model.DBRecordsToDisplayRecords(ctx, app.logger, dbItems, quote.VATRate)
	validUntil := quote.CreatedAt.In(app.loc).AddDate(0, 0, 30)

	return &loadedQuoteDoc{
		Quote:             quote,
		Items:             displayItems,
		Totals:            totals,
		Settings:          settings,
		DefaultValidUntil: validUntil,
	}, 0, ""
}

func (app *Application) renderPrintQuote(w http.ResponseWriter, r *http.Request, templateName string) {
	user := currentUser(r)
	loc := app.localizer(r)

	loaded, errStatus, errMsg := app.loadQuoteForExport(r.Context(), user.ID, r.URL.Query().Get("id"), r.URL.Query().Get("version"))
	if errStatus != 0 {
		http.Error(w, errMsg, errStatus)
		return
	}

	validUntil := loaded.DefaultValidUntil
	data := QuotePrintData{
		BasePageData:            app.basePageData(r, loc, user),
		Quote:                   loaded.Quote,
		Items:                   loaded.Items,
		Settings:                loaded.Settings,
		SumTotalValue:           loaded.Totals.SumTotalValue,
		SumTotalMarkup:          loaded.Totals.SumTotalMarkup,
		SumTotalValueWithMarkup: loaded.Totals.SumTotalValueWithMarkup,
		SumVAT:                  loaded.Totals.SumVAT,
		SumTotalValueWithVAT:    loaded.Totals.SumTotalValueWithVAT,
		VatRate:                 loaded.Quote.VATRate / 100.0,
		ValidUntil:              &validUntil,
		JSConfig:                printJSConfig(loc),
	}

	app.render(w, r, templateName, data)
}

func (app *Application) printQuoteHandler(w http.ResponseWriter, r *http.Request) {
	app.renderPrintQuote(w, r, "quote_print.html")
}

func (app *Application) printQuoteAltHandler(w http.ResponseWriter, r *http.Request) {
	app.renderPrintQuote(w, r, "quote_print_alt.html")
}
