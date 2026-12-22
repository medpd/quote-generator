package main

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
)

func (app *Application) saveQuoteHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	if !requirePost(w, r, "/") {
		return
	}

	quoteName := strings.TrimSpace(r.FormValue("quote_name"))
	if quoteName == "" {
		quoteName = fmt.Sprintf("Oferta - %s", time.Now().In(warsawLoc).Format("2006-01-02 15:04"))
	}

	dbRecords, err := app.store.GetAll(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to get records for saving quote", slog.Any("error", err))
		http.Error(w, "Error getting records", http.StatusInternalServerError)
		return
	}

	if len(dbRecords) == 0 {
		redirectFlash(w, r, "error", "/new", "Nie można zapisać pustej oferty.")
		return
	}

	clientName := strings.TrimSpace(r.FormValue("client_company_name"))
	if clientName == "" {
		clientName, _ = app.store.GetSetting(ctx, "client_company_name", user.ID)
	}
	if clientName == "" {
		clientName = "N/A"
	}

	vatRatePct := app.activeDraftVATRate(ctx, user.ID)
	if rawVAT := strings.TrimSpace(r.FormValue("vat_rate")); rawVAT != "" {
		parsedVAT, parseErr := model.ParseVATRate(rawVAT)
		if parseErr != nil {
			redirectFlash(w, r, "error", "/new", parseErr.Error())
			return
		}
		vatRatePct = parsedVAT
	}

	_, totals := model.DBRecordsToDisplayRecords(ctx, app.logger, dbRecords, vatRatePct)

	// If saving without changing the name of the loaded quote (or matching an existing
	// quote with the exact same name), save as a new version under the same quote ID.
	var targetQuoteID int
	if draftMeta, err := app.store.GetDraftMeta(ctx, user.ID); err == nil && draftMeta != nil {
		if draftMeta.SourceQuoteID > 0 && strings.TrimSpace(draftMeta.QuoteName) == quoteName {
			targetQuoteID = draftMeta.SourceQuoteID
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

	if targetQuoteID > 0 {
		newVersion, err := app.store.SaveNewQuoteVersionTx(
			ctx, targetQuoteID, user.ID, quoteName, clientName, vatRatePct,
			totals.SumTotalValueWithMarkup, totals.SumTotalValueWithVAT, totals.SumTotalMarkup, dbRecords,
		)
		if err == nil {
			if err := app.store.LogActivity(ctx, user.ID, model.ActionSaveVersion, fmt.Sprintf("%s (v%d)", quoteName, newVersion)); err != nil {
				app.logger.WarnContext(ctx, "activity log failed", "err", err)
			}
			app.logger.InfoContext(ctx, "Quote version saved successfully", slog.Int("quoteID", targetQuoteID), slog.Int("version", newVersion), slog.String("name", quoteName))
			redirectFlash(w, r, "message", "/quotes", fmt.Sprintf("Zapisano ofertę #%d jako wersję v%d", targetQuoteID, newVersion))
			return
		}
		if errors.Is(err, store.ErrQuoteArchived) {
			redirectFlash(w, r, "error", "/new", "Oferta o tej nazwie jest zarchiwizowana. Zmień nazwę oferty lub przywróć jej status.")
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
		quoteNumber := model.GenerateQuoteNumber(user.ID, warsawLoc)
		quoteID, err = app.store.SaveQuoteFromDraftTx(ctx, user.ID, quoteName, clientName, quoteNumber, vatRatePct, totals.SumTotalValueWithMarkup, totals.SumTotalValueWithVAT, totals.SumTotalMarkup, dbRecords)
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
	allQuotes, err := app.store.GetAllQuotes(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch quotes", slog.Any("error", err))
		http.Error(w, "Error fetching quotes", http.StatusInternalServerError)
		return
	}

	statusFilter := r.URL.Query().Get("status")
	if !model.IsValidQuoteStatus(statusFilter) {
		statusFilter = ""
	}

	var countActive, countWon, countArchived int
	filtered := make([]model.Quote, 0, len(allQuotes))
	for _, q := range allQuotes {
		switch q.Status {
		case model.QuoteStatusWon:
			countWon++
		case model.QuoteStatusArchived:
			countArchived++
		default:
			countActive++
		}
		if statusFilter == "" || q.Status == statusFilter {
			filtered = append(filtered, q)
		}
	}

	data := QuotesPageData{
		Quotes:          filtered,
		StatusFilter:    statusFilter,
		CountAll:        len(allQuotes),
		CountActive:     countActive,
		CountWon:        countWon,
		CountArchived:   countArchived,
		Error:           r.URL.Query().Get("error"),
		Message:         r.URL.Query().Get("message"),
		IsAuthenticated: true,
		IsAdmin:         user.IsAdmin,
	}

	app.render(w, r, "quotes.html", data)
}

func (app *Application) updateQuoteStatusHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)

	redirectPath := "/quotes"
	if r.FormValue("redirect_to") == "dashboard" {
		redirectPath = "/"
	} else if filter := r.FormValue("redirect_status"); model.IsValidQuoteStatus(filter) {
		redirectPath = "/quotes?status=" + filter
	}

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", redirectPath, "Nieprawidłowe ID oferty")
		return
	}

	status := r.FormValue("status")
	if !model.IsValidQuoteStatus(status) {
		redirectFlash(w, r, "error", redirectPath, "Nieprawidłowy status oferty")
		return
	}

	if err := app.store.UpdateQuoteStatus(ctx, quoteID, user.ID, status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", redirectPath, "Nie znaleziono oferty")
			return
		}
		app.logger.ErrorContext(ctx, "Failed to update quote status", slog.Int("quoteID", quoteID), slog.String("status", status), slog.Any("error", err))
		redirectFlash(w, r, "error", redirectPath, "Nie udało się zmienić statusu oferty")
		return
	}

	label := quoteStatusLabel(status)
	if err := app.store.LogActivity(ctx, user.ID, model.ActionQuoteStatus, fmt.Sprintf("ID %d → %s", quoteID, label)); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Updated quote status", slog.Int("quoteID", quoteID), slog.String("status", status))
	if redirectPath == "/" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	redirectFlash(w, r, "message", redirectPath, fmt.Sprintf("Status oferty został zmieniony na: %s", label))
}

func (app *Application) loadQuoteHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)

	if !requirePost(w, r, "/quotes") {
		return
	}

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/quotes", "Nieprawidłowe ID oferty")
		return
	}

	quoteName, err := app.store.LoadQuoteToDraftTx(ctx, quoteID, user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", "/quotes", "Nie znaleziono oferty")
			return
		}
		if errors.Is(err, store.ErrQuoteArchived) {
			redirectFlash(w, r, "error", "/quotes", "Nie można edytować zarchiwizowanej oferty. Zmień jej status, aby ją wczytać.")
			return
		}
		app.logger.ErrorContext(ctx, "Failed to load quote into draft", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/quotes", "Nie udało się wczytać pozycji oferty")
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
	if !requirePost(w, r, "/quotes") {
		return
	}

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/quotes", "Nieprawidłowe ID oferty do usunięcia")
		return
	}

	err = app.store.DeleteQuote(ctx, quoteID, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to delete quote", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/quotes", "Nie udało się usunąć oferty")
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

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/quotes", "Nieprawidłowe ID oferty")
		return
	}

	if _, err := app.store.GetQuote(ctx, quoteID, user.ID); err != nil {
		redirectFlash(w, r, "error", "/quotes", "Nie znaleziono oferty")
		return
	}

	if _, err := app.store.CopyQuote(ctx, quoteID, user.ID); err != nil {
		app.logger.ErrorContext(ctx, "Failed to duplicate quote", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/quotes", "Nie udało się zduplikować oferty")
		return
	}

	redirectFlash(w, r, "message", "/quotes", "Oferta została zduplikowana")
}

func (app *Application) exportQuotesCSVHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)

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
		"ID Oferty", "Nazwa oferty", "Numer oferty", "Klient", "Data utworzenia",
		"Suma oferty netto", "Suma oferty brutto", "Marża całkowita",
		"ID pozycji", "Nazwa pozycji", "Cena jdn. netto", "Ilość", "Marża %", "Komentarz", "Gwarancja", "Status", "Wersja", "Stawka VAT %",
	}
	if err := writer.Write(header); err != nil {
		app.logger.ErrorContext(ctx, "Failed to write CSV header", slog.Any("error", err))
		return
	}

	for _, q := range quotes {
		items := itemsByQuote[q.ID]
		createdStr := q.CreatedAt.In(warsawLoc).Format("2006-01-02 15:04")
		statusStr := quoteStatusLabel(q.Status)
		versionStr := fmt.Sprintf("v%d", q.Version)
		vatRateStr := formatPercent(q.VATRate)
		if len(items) == 0 {
			row := []string{
				strconv.Itoa(q.ID), sanitizeCSVCell(q.Name), sanitizeCSVCell(q.QuoteNumber), sanitizeCSVCell(q.ClientCompanyName),
				createdStr,
				fmt.Sprintf("%.2f", q.TotalValue), fmt.Sprintf("%.2f", q.TotalValueWithVAT),
				fmt.Sprintf("%.2f", q.TotalMarkup),
				"", "", "", "", "", "", "", statusStr, versionStr, vatRateStr,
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
				fmt.Sprintf("%.2f", q.TotalValue), fmt.Sprintf("%.2f", q.TotalValueWithVAT),
				fmt.Sprintf("%.2f", q.TotalMarkup),
				strconv.Itoa(item.ID), sanitizeCSVCell(item.Name), item.Value,
				strconv.Itoa(item.Quantity), item.Markup, sanitizeCSVCell(item.Comments), sanitizeCSVCell(item.Gwarancja), statusStr, versionStr, vatRateStr,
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

	data := QuoteVersionsPageData{
		Quote:           quote,
		Versions:        versions,
		IsAuthenticated: true,
		IsAdmin:         user.IsAdmin,
	}
	app.render(w, r, "quote_versions.html", data)
}

func (app *Application) renderPrintQuote(w http.ResponseWriter, r *http.Request, templateName string) {
	ctx := r.Context()
	user := currentUser(r)
	quoteIDStr := r.URL.Query().Get("id")
	quoteID, err := strconv.Atoi(quoteIDStr)
	if err != nil || quoteID <= 0 {
		app.logger.ErrorContext(ctx, "Invalid Quote ID for printing", slog.String("quoteIDStr", quoteIDStr), slog.Any("error", err))
		http.Error(w, "Invalid Quote ID", http.StatusBadRequest)
		return
	}

	quote, err := app.store.GetQuote(ctx, quoteID, user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Quote not found", http.StatusNotFound)
			return
		}
		app.logger.ErrorContext(ctx, "Failed to fetch quote for printing", slog.Int("quoteID", quoteID), slog.Any("error", err))
		http.Error(w, "Could not load quote details", http.StatusInternalServerError)
		return
	}

	var dbItems []model.DBRecord
	if verStr := r.URL.Query().Get("version"); verStr != "" {
		ver, verErr := strconv.Atoi(verStr)
		if verErr != nil || ver <= 0 {
			http.Error(w, "Invalid Quote Version", http.StatusBadRequest)
			return
		}
		qv, vItems, vErr := app.store.GetQuoteVersionItems(ctx, quoteID, ver, user.ID)
		if vErr != nil {
			if errors.Is(vErr, sql.ErrNoRows) {
				http.Error(w, "Quote version not found", http.StatusNotFound)
				return
			}
			app.logger.ErrorContext(ctx, "Failed to fetch quote version items", slog.Int("quoteID", quoteID), slog.Int("version", ver), slog.Any("error", vErr))
			http.Error(w, "Could not load quote version", http.StatusInternalServerError)
			return
		}
		quoteCopy := *quote
		quoteCopy.Version = qv.Version
		quoteCopy.Name = qv.Name
		quoteCopy.ClientCompanyName = qv.ClientCompanyName
		quoteCopy.VATRate = qv.VATRate
		quoteCopy.CreatedAt = qv.CreatedAt
		quote = &quoteCopy
		dbItems = vItems
	} else {
		dbItems, err = app.store.GetQuoteItems(ctx, quoteID, user.ID)
		if err != nil {
			app.logger.ErrorContext(ctx, "Failed to fetch quote items for printing", slog.Int("quoteID", quoteID), slog.Any("error", err))
			http.Error(w, "Could not load quote items", http.StatusInternalServerError)
			return
		}
	}

	settings, err := app.store.GetAllSettings(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch settings for printing", slog.Any("error", err))
		settings = make(map[string]string)
	}

	activeVATRate := quote.VATRate
	displayItems, totals := model.DBRecordsToDisplayRecords(ctx, app.logger, dbItems, activeVATRate)
	validUntil := quote.CreatedAt.In(warsawLoc).AddDate(0, 0, 30)

	data := QuotePrintData{
		Quote:                   quote,
		Items:                   displayItems,
		Settings:                settings,
		SumTotalValue:           totals.SumTotalValue,
		SumTotalMarkup:          totals.SumTotalMarkup,
		SumTotalValueWithMarkup: totals.SumTotalValueWithMarkup,
		SumVAT:                  totals.SumVAT,
		SumTotalValueWithVAT:    totals.SumTotalValueWithVAT,
		VatRate:                 activeVATRate / 100.0,
		ValidUntil:              &validUntil,
		IsAuthenticated:         true,
		IsAdmin:                 user.IsAdmin,
	}

	app.render(w, r, templateName, data)
}

func (app *Application) printQuoteHandler(w http.ResponseWriter, r *http.Request) {
	app.renderPrintQuote(w, r, "quote_print.html")
}

func (app *Application) printQuoteAltHandler(w http.ResponseWriter, r *http.Request) {
	app.renderPrintQuote(w, r, "quote_print_alt.html")
}
