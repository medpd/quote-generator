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
		totalRevenueG += model.ToGrosze(q.TotalValue)
		totalRevenueWithVATG += model.ToGrosze(q.TotalValueWithVAT)
		totalMarkupEarnedG += model.ToGrosze(q.TotalMarkup)
		switch q.Status {
		case model.QuoteStatusWon:
			wonQuotes++
		case model.QuoteStatusArchived:
			archivedQuotes++
		default:
			activeQuotes++
		}
	}

	avgQuote := 0.0
	if len(quotes) > 0 {
		avgQuote = model.FromGrosze(model.RoundDiv(totalRevenueG, int64(len(quotes))))
	}

	quoteCount := 5
	if len(quotes) < quoteCount {
		quoteCount = len(quotes)
	}

	data := DashboardData{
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
		IsAuthenticated:     true,
		IsAdmin:             user.IsAdmin,
	}

	app.render(w, r, "dashboard.html", data)
}

func (app *Application) indexHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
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
			errorMessage = "Nieprawidłowe ID rekordu do edycji."
		} else {
			dbEditRec, getErr := app.store.GetByID(ctx, editIDInt, user.ID)
			if getErr != nil {
				errorMessage = fmt.Sprintf("Nie znaleziono rekordu o ID %d do edycji.", editIDInt)
			} else {
				valueF, _ := strconv.ParseFloat(dbEditRec.Value, 64)
				markupF, _ := strconv.ParseFloat(dbEditRec.Markup, 64)
				editRecord = &model.DisplayRecord{
					ID:        dbEditRec.ID,
					Name:      dbEditRec.Name,
					Value:     valueF,
					Quantity:  dbEditRec.Quantity,
					Markup:    markupF,
					VATRate:   vatRatePct,
					Comments:  dbEditRec.Comments,
					Gwarancja: dbEditRec.Gwarancja,
				}
			}
		}
	}

	activity, _ := app.store.GetRecentActivity(ctx, user.ID, 10)

	clientCompanyName, _ := app.store.GetSetting(ctx, "client_company_name", user.ID)
	var quoteName string
	var editingQuoteID, editingQuoteVersion int
	if draftMeta, err := app.store.GetDraftMeta(ctx, user.ID); err == nil && draftMeta != nil {
		quoteName = draftMeta.QuoteName
		if draftMeta.ClientCompanyName != "" {
			clientCompanyName = draftMeta.ClientCompanyName
		}
		if draftMeta.SourceQuoteID > 0 && draftMeta.SourceVersion > 0 {
			editingQuoteID = draftMeta.SourceQuoteID
			editingQuoteVersion = draftMeta.SourceVersion
		}
	}

	data := PageData{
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
		IsAuthenticated:         true,
		IsAdmin:                 user.IsAdmin,
		Activity:                activity,
		ClientCompanyName:       clientCompanyName,
		QuoteName:               quoteName,
		EditingQuoteID:          editingQuoteID,
		EditingQuoteVersion:     editingQuoteVersion,
	}

	app.render(w, r, "index.html", data)
}

func (app *Application) addHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	if !requirePost(w, r, "/new") {
		return
	}

	name := r.FormValue("name")
	quantityStr := r.FormValue("quantity")
	comments := r.FormValue("comments")
	gwarancja := r.FormValue("gwarancja")

	if name == "" {
		redirectFlash(w, r, "error", "/new", "Nazwa nie może być pusta")
		return
	}

	vatRateFrac := app.activeDraftVATRate(ctx, user.ID) / 100.0
	valueFloat, err := parseAndCalculateNetValue(r, vatRateFrac)
	if err != nil {
		redirectFlash(w, r, "error", "/new", err.Error())
		return
	}

	markupFloat, err := parseMarkupValue(r)
	if err != nil {
		redirectFlash(w, r, "error", "/new", err.Error())
		return
	}

	valueRounded := math.Round(valueFloat*100) / 100
	valueStrToStore := fmt.Sprintf("%.2f", valueRounded)
	markupStrToStore := fmt.Sprintf("%.2f", markupFloat)

	quantity, err := strconv.Atoi(quantityStr)
	if err != nil || quantity <= 0 {
		redirectFlash(w, r, "error", "/new", "Ilość musi być dodatnią liczbą całkowitą.")
		return
	}

	_, err = app.store.Create(ctx, user.ID, name, valueStrToStore, quantity, markupStrToStore, comments, gwarancja)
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
	if r.Method != http.MethodGet {
		http.Redirect(w, r, "/new", http.StatusSeeOther)
		return
	}

	idStr := r.URL.Query().Get("id")
	if idStr == "" {
		redirectFlash(w, r, "error", "/new", "Nie podano ID rekordu do edycji")
		return
	}
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		redirectFlash(w, r, "error", "/new", "Nieprawidłowe ID rekordu do edycji")
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/new?edit=%d", id), http.StatusSeeOther)
}

func (app *Application) updateHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	if !requirePost(w, r, "/new") {
		return
	}

	name := r.FormValue("name")
	quantityStr := r.FormValue("quantity")
	comments := r.FormValue("comments")
	gwarancja := r.FormValue("gwarancja")

	id, err := parseFormID(r, "id")
	if err != nil {
		redirectFlash(w, r, "error", "/new", "Nieprawidłowe ID rekordu do aktualizacji")
		return
	}

	if name == "" {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), "Nazwa nie może być pusta")
		return
	}

	vatRateFrac := app.activeDraftVATRate(ctx, user.ID) / 100.0
	valueFloat, err := parseAndCalculateNetValue(r, vatRateFrac)
	if err != nil {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), err.Error())
		return
	}

	markupFloat, err := parseMarkupValue(r)
	if err != nil {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), err.Error())
		return
	}

	valueRounded := math.Round(valueFloat*100) / 100
	valueStrToStore := fmt.Sprintf("%.2f", valueRounded)
	markupStrToStore := fmt.Sprintf("%.2f", markupFloat)

	quantity, err := strconv.Atoi(quantityStr)
	if err != nil || quantity <= 0 {
		redirectFlash(w, r, "error", fmt.Sprintf("/new?edit=%d", id), "Ilość musi być liczbą dodatnią.")
		return
	}

	rowsAffected, err := app.store.Update(ctx, id, user.ID, name, valueStrToStore, quantity, markupStrToStore, comments, gwarancja)
	if err != nil {
		app.logger.ErrorContext(ctx, "Error updating record", slog.Int("id", id), slog.Any("error", err))
		http.Error(w, "Error updating record", http.StatusInternalServerError)
		return
	}

	if rowsAffected == 0 {
		redirectFlash(w, r, "error", "/new", "Nie znaleziono rekordu do aktualizacji")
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
	if !requirePost(w, r, "/new") {
		return
	}

	id, err := parseFormID(r, "id")
	if err != nil {
		redirectFlash(w, r, "error", "/new", "Nieprawidłowe ID rekordu do usunięcia")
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
	if !requirePost(w, r, "/new") {
		return
	}

	if err := app.store.DeleteAll(ctx, user.ID); err != nil {
		app.logger.ErrorContext(ctx, "Error clearing draft", slog.Any("error", err))
		http.Error(w, "Error clearing draft", http.StatusInternalServerError)
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionClear, "szkic"); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}

	app.logger.InfoContext(ctx, "Cleared draft")
	http.Redirect(w, r, "/new", http.StatusSeeOther)
}

func (app *Application) draftVATHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	if !requirePost(w, r, "/new") {
		return
	}

	redirectTo := "/new"
	if editID, err := parseFormID(r, "edit_id"); err == nil {
		redirectTo = fmt.Sprintf("/new?edit=%d", editID)
	}

	rate, err := model.ParseVATRate(r.FormValue("vat_rate"))
	if err != nil {
		redirectFlash(w, r, "error", redirectTo, err.Error())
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
		http.Error(w, `{"error":"Nieprawidłowe dane kolejności"}`, http.StatusBadRequest)
		return
	}

	if err := app.store.Reorder(ctx, user.ID, payload.IDs); err != nil {
		app.logger.WarnContext(ctx, "Failed to reorder records", slog.Int("userID", user.ID), slog.Any("error", err))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprint(w, `{"error":"Nie udało się zapisać kolejności pozycji"}`)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, `{"status":"ok"}`)
}
