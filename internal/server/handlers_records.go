package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/medpd/quote-generator/internal/model"
)

func (app *Application) dashboardHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	quotes, err := app.store.GetAllQuotes(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch quotes for dashboard", slog.Any("error", err))
		http.Error(w, "Error fetching quotes", http.StatusInternalServerError)
		return
	}

	dbRecords, err := app.store.GetAll(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch draft data for dashboard", slog.Any("error", err))
	}
	draftItemCount := len(dbRecords)
	draftVATRate := app.activeDraftVATRate(ctx, user.ID)
	_, draftTotals := model.DBRecordsToDisplayRecords(ctx, app.logger, dbRecords, draftVATRate)
	draftTotal := draftTotals.SumTotalValueWithMarkup

	var totalRevenueG, totalRevenueWithVATG, totalMarkupEarnedG int64
	var activeQuotes, wonQuotes, archivedQuotes int
	for _, q := range quotes {
		switch q.Status {
		case model.QuoteStatusWon:
			wonQuotes++
			totalRevenueG += model.ToGrosze(q.TotalValue)
			totalRevenueWithVATG += model.ToGrosze(q.TotalValueWithVAT)
			totalMarkupEarnedG += model.ToGrosze(q.TotalMarkup)
		case model.QuoteStatusArchived:
			archivedQuotes++
		default:
			activeQuotes++
		}
	}

	avgQuote := 0.0
	if wonQuotes > 0 {
		avgQuote = model.FromGrosze(model.RoundDiv(totalRevenueG, int64(wonQuotes)))
	}

	quoteCount := 5
	if len(quotes) < quoteCount {
		quoteCount = len(quotes)
	}

	sharedCount, err := app.store.CountSharedQuotesWithUser(ctx, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to count shared quotes for dashboard", slog.Any("error", err))
		sharedCount = 0
	}

	data := DashboardData{
		BasePageData:        app.basePageData(r, loc, user),
		Quotes:              quotes[:quoteCount],
		TotalQuotes:         len(quotes),
		ActiveQuotes:        activeQuotes,
		WonQuotes:           wonQuotes,
		ArchivedQuotes:      archivedQuotes,
		TotalRevenue:        model.FromGrosze(totalRevenueG),
		TotalRevenueWithVAT: model.FromGrosze(totalRevenueWithVATG),
		TotalMarkupEarned:   model.FromGrosze(totalMarkupEarnedG),
		AverageQuoteValue:   avgQuote,
		DraftItemCount:      draftItemCount,
		DraftTotalValue:     draftTotal,
		SharedQuotesCount:   sharedCount,
	}

	app.render(w, r, "dashboard.html", data)
}

func (app *Application) indexHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	errorMessage := r.URL.Query().Get("error")
	editIDStr := r.URL.Query().Get("edit")

	vatRatePct := app.activeDraftVATRate(ctx, user.ID)
	displayRecords, sumTotalValue, sumTotalMarkup, sumTotalValueWithMarkup, sumTotalValueWithVAT, err := app.fetchAndPrepareDisplayData(ctx, user.ID, vatRatePct)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to fetch data for display", slog.String("path", r.URL.Path), slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	var editRecord *model.DisplayRecord
	if editIDStr != "" {
		editIDInt, convErr := strconv.Atoi(editIDStr)
		if convErr != nil {
			errorMessage = loc.T("error.record_edit_id_invalid")
		} else {
			dbEditRec, getErr := app.store.GetByID(ctx, editIDInt, user.ID)
			if getErr != nil {
				errorMessage = loc.Tf("error.record_edit_not_found", editIDInt)
			} else {
				valueF, _ := strconv.ParseFloat(dbEditRec.Value, 64)
				markupF, _ := strconv.ParseFloat(dbEditRec.Markup, 64)
				editRecord = &model.DisplayRecord{
					ID:          dbEditRec.ID,
					Name:        dbEditRec.Name,
					Value:       valueF,
					Quantity:    dbEditRec.Quantity,
					Markup:      markupF,
					VATRate:     vatRatePct,
					Comments:    dbEditRec.Comments,
					Gwarancja:   dbEditRec.Gwarancja,
					Description: dbEditRec.Description,
					Link:        dbEditRec.Link,
				}
			}
		}
	}

	activity, _ := app.store.GetRecentActivity(ctx, user.ID, 10)

	clients, err := app.store.ListClients(ctx, user.ID, "")
	if err != nil {
		app.logger.WarnContext(ctx, "Failed to list clients for draft editor", slog.Any("error", err))
	}

	var (
		clientID                int
		clientCompanyName       string
		clientAddress           string
		clientVatID             string
		clientContactName       string
		clientEmail             string
		clientPhone             string
		quoteName               string
		editingSharedOwnerEmail string
		editingQuoteID          int
		editingQuoteVersion     int
	)
	if draftMeta, err := app.store.GetDraftMeta(ctx, user.ID); err == nil && draftMeta != nil {
		quoteName = draftMeta.QuoteName
		if draftMeta.ClientID != nil {
			clientID = *draftMeta.ClientID
		}
		clientCompanyName = draftMeta.ClientCompanyName
		clientAddress = draftMeta.ClientAddress
		clientVatID = draftMeta.ClientVatID
		clientContactName = draftMeta.ClientContactName
		clientEmail = draftMeta.ClientEmail
		clientPhone = draftMeta.ClientPhone
		if draftMeta.SourceQuoteID > 0 && draftMeta.SourceVersion > 0 {
			editingQuoteID = draftMeta.SourceQuoteID
			editingQuoteVersion = draftMeta.SourceVersion
			if draftMeta.IsSharedSource {
				editingSharedOwnerEmail = draftMeta.SourceOwnerEmail
			}
		}
	}

	data := PageData{
		BasePageData:            app.basePageData(r, loc, user),
		Records:                 displayRecords,
		Error:                   errorMessage,
		Message:                 r.URL.Query().Get("message"),
		EditRecord:              editRecord,
		SumTotalValue:           sumTotalValue,
		SumTotalMarkup:          sumTotalMarkup,
		SumTotalValueWithMarkup: sumTotalValueWithMarkup,
		SumTotalValueWithVAT:    sumTotalValueWithVAT,
		VatRate:                 vatRatePct / 100.0,
		VATRatePercent:          vatRatePct,
		Activity:                activity,
		Clients:                 clients,
		ClientID:                clientID,
		ClientCompanyName:       clientCompanyName,
		ClientAddress:           clientAddress,
		ClientVatID:             clientVatID,
		ClientContactName:       clientContactName,
		ClientEmail:             clientEmail,
		ClientPhone:             clientPhone,
		QuoteName:               quoteName,
		EditingQuoteID:          editingQuoteID,
		EditingQuoteVersion:     editingQuoteVersion,
		EditingSharedOwnerEmail: editingSharedOwnerEmail,
		JSConfig:                editorJSConfig(loc),
	}

	app.render(w, r, "index.html", data)
}

func (app *Application) addHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	if !requirePost(w, r, "/new") {
		return
	}

	name := r.FormValue("name")
	quantityStr := r.FormValue("quantity")
	comments := r.FormValue("comments")
	gwarancja := r.FormValue("gwarancja")
	description := model.NormalizeItemDescription(r.FormValue("description"))
	link, err := model.NormalizeItemLink(r.FormValue("link"))
	if err != nil {
		redirectFlash(w, r, "error", "/new", loc.T("error.link_invalid"))
		return
	}

	if name == "" {
		redirectFlash(w, r, "error", "/new", loc.T("error.name_empty"))
		return
	}

	vatRateFrac := app.activeDraftVATRate(ctx, user.ID) / 100.0
	valueFloat, err := parseAndCalculateNetValue(r, vatRateFrac, loc)
	if err != nil {
		redirectFlash(w, r, "error", "/new", err.Error())
		return
	}

	markupFloat, err := parseMarkupValue(r, loc)
	if err != nil {
		redirectFlash(w, r, "error", "/new", err.Error())
		return
	}

	valueRounded := math.Round(valueFloat*100) / 100
	valueStrToStore := fmt.Sprintf("%.2f", valueRounded)
	markupStrToStore := fmt.Sprintf("%.2f", markupFloat)

	quantity, err := strconv.Atoi(quantityStr)
	if err != nil || quantity <= 0 {
		redirectFlash(w, r, "error", "/new", loc.T("error.quantity_positive_int"))
		return
	}

	_, err = app.store.Create(ctx, user.ID, name, valueStrToStore, quantity, markupStrToStore, comments, gwarancja, description, link)
	if err != nil {
		app.logger.ErrorContext(ctx, "Error creating record", slog.Any("error", err))
		http.Error(w, "Error creating record", http.StatusInternalServerError)
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionAdd, name); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Added record",
		slog.String("name", name),
		slog.String("storedValue", valueStrToStore),
		slog.Int("quantity", quantity),
		slog.String("markup", markupStrToStore))
	http.Redirect(w, r, "/new", http.StatusSeeOther)
}

func (app *Application) editHandler(w http.ResponseWriter, r *http.Request) {
	loc := app.localizer(r)
	if r.Method != http.MethodGet {
		http.Redirect(w, r, "/new", http.StatusSeeOther)
		return
	}

	idStr := r.URL.Query().Get("id")
	if idStr == "" {
		redirectFlash(w, r, "error", "/new", loc.T("error.record_edit_id_missing"))
		return
	}
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		redirectFlash(w, r, "error", "/new", loc.T("error.record_edit_id_invalid"))
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/new?edit=%d", id), http.StatusSeeOther)
}

func (app *Application) updateHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	if !requirePost(w, r, "/new") {
		return
	}

	name := r.FormValue("name")
	quantityStr := r.FormValue("quantity")
	comments := r.FormValue("comments")
	gwarancja := r.FormValue("gwarancja")
	description := model.NormalizeItemDescription(r.FormValue("description"))

	id, err := parseFormID(r, "id")
	if err != nil {
		redirectFlash(w, r, "error", "/new", loc.T("error.record_update_id_invalid"))
		return
	}

	link, err := model.NormalizeItemLink(r.FormValue("link"))
	if err != nil {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), loc.T("error.link_invalid"))
		return
	}

	if name == "" {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), loc.T("error.name_empty"))
		return
	}

	vatRateFrac := app.activeDraftVATRate(ctx, user.ID) / 100.0
	valueFloat, err := parseAndCalculateNetValue(r, vatRateFrac, loc)
	if err != nil {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), err.Error())
		return
	}

	markupFloat, err := parseMarkupValue(r, loc)
	if err != nil {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), err.Error())
		return
	}

	valueRounded := math.Round(valueFloat*100) / 100
	valueStrToStore := fmt.Sprintf("%.2f", valueRounded)
	markupStrToStore := fmt.Sprintf("%.2f", markupFloat)

	quantity, err := strconv.Atoi(quantityStr)
	if err != nil || quantity <= 0 {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), loc.T("error.quantity_positive"))
		return
	}

	rowsAffected, err := app.store.Update(ctx, id, user.ID, name, valueStrToStore, quantity, markupStrToStore, comments, gwarancja, description, link)
	if err != nil {
		app.logger.ErrorContext(ctx, "Error updating record", slog.Int("id", id), slog.Any("error", err))
		http.Error(w, "Error updating record", http.StatusInternalServerError)
		return
	}

	if rowsAffected == 0 {
		redirectFlash(w, r, "error", "/new", loc.T("error.record_update_not_found"))
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionEdit, name); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Updated record",
		slog.Int("id", id),
		slog.String("name", name),
		slog.String("storedValue", valueStrToStore),
		slog.Int("quantity", quantity),
		slog.String("markup", markupStrToStore))
	http.Redirect(w, r, "/new", http.StatusSeeOther)
}

func (app *Application) deleteHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	if !requirePost(w, r, "/new") {
		return
	}

	id, err := parseFormID(r, "id")
	if err != nil {
		redirectFlash(w, r, "error", "/new", loc.T("error.record_delete_id_invalid"))
		return
	}

	_, err = app.store.Delete(ctx, id, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Error deleting record", slog.Int("id", id), slog.Any("error", err))
		http.Error(w, "Error deleting record", http.StatusInternalServerError)
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionDelete, fmt.Sprintf("ID %d", id)); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Deleted record", slog.Int("id", id))
	http.Redirect(w, r, "/new", http.StatusSeeOther)
}

func (app *Application) clearDraftHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	if !requirePost(w, r, "/new") {
		return
	}

	if err := app.store.DeleteAll(ctx, user.ID); err != nil {
		app.logger.ErrorContext(ctx, "Error clearing draft", slog.Any("error", err))
		http.Error(w, "Error clearing draft", http.StatusInternalServerError)
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionClear, loc.T("activity.draft_detail")); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Cleared draft")
	http.Redirect(w, r, "/new", http.StatusSeeOther)
}

func (app *Application) draftVATHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)
	if !requirePost(w, r, "/new") {
		return
	}

	redirectTo := "/new"
	if editID, err := parseFormID(r, "edit_id"); err == nil {
		redirectTo = fmt.Sprintf("/new?edit=%d", editID)
	}

	rate, err := model.ParseVATRate(r.FormValue("vat_rate"))
	if err != nil {
		redirectFlash(w, r, "error", redirectTo, localizeVATError(loc, err))
		return
	}

	if err := app.store.SetDraftVATRate(ctx, user.ID, rate); err != nil {
		app.logger.ErrorContext(ctx, "Error updating draft VAT rate", slog.Float64("vatRate", rate), slog.Any("error", err))
		http.Error(w, "Error updating VAT rate", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, redirectTo, http.StatusSeeOther)
}

func (app *Application) reorderHandler(w http.ResponseWriter, r *http.Request) {
	loc := app.localizer(r)
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx := r.Context()
	user := currentUser(r)

	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var payload struct {
		IDs []int `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("error.reorder_invalid")})
		return
	}

	if err := app.store.Reorder(ctx, user.ID, payload.IDs); err != nil {
		app.logger.WarnContext(ctx, "Failed to reorder records", slog.Int("userID", user.ID), slog.Any("error", err))
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": loc.T("error.reorder_save_failed")})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
