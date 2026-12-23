package server

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/importer"
	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
)

func legacyPlaceholderClientNames(loc *i18n.Localizer) []string {
	names := []string{
		"nazwa firmy klienta",
		"client company name",
		"n/a",
	}
	if loc != nil {
		names = append(names, loc.T("print.default_client_name"), loc.T("common.na"))
	}
	return names
}

func readClientForm(r *http.Request) model.Client {
	return model.Client{
		CompanyName: importer.SanitizeField(r.FormValue("company_name"), 200),
		VatID:       importer.SanitizeField(r.FormValue("vat_id"), 64),
		Address:     importer.SanitizeField(r.FormValue("address"), 500),
		ContactName: importer.SanitizeField(r.FormValue("contact_name"), 200),
		Email:       importer.SanitizeField(r.FormValue("email"), 200),
		Phone:       importer.SanitizeField(r.FormValue("phone"), 64),
		Notes:       importer.SanitizeField(r.FormValue("notes"), 2000),
	}
}

func readQuoteClientSnapshotForm(r *http.Request) model.ClientSnapshot {
	return model.ClientSnapshot{
		CompanyName: importer.SanitizeField(r.FormValue("client_company_name"), 200),
		VatID:       importer.SanitizeField(r.FormValue("client_vat_id"), 64),
		Address:     importer.SanitizeField(r.FormValue("client_address"), 500),
		ContactName: importer.SanitizeField(r.FormValue("client_contact_name"), 200),
		Email:       importer.SanitizeField(r.FormValue("client_email"), 200),
		Phone:       importer.SanitizeField(r.FormValue("client_phone"), 64),
	}
}

func (app *Application) clientsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	searchQuery := strings.TrimSpace(r.URL.Query().Get("q"))
	clients, err := app.store.ListClients(ctx, user.ID, searchQuery)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to list clients", slog.Any("error", err))
		http.Error(w, "Error loading clients", http.StatusInternalServerError)
		return
	}

	errorMsg := r.URL.Query().Get("error")
	var editClient *model.Client
	if editIDStr := strings.TrimSpace(r.URL.Query().Get("edit")); editIDStr != "" {
		editID, convErr := strconv.Atoi(editIDStr)
		if convErr != nil || editID <= 0 {
			errorMsg = loc.T("clients.error_invalid_id")
		} else {
			c, getErr := app.store.GetClient(ctx, user.ID, editID)
			if getErr != nil {
				errorMsg = loc.T("clients.error_not_found")
			} else {
				editClient = c
			}
		}
	}

	unlinkedCount, err := app.store.CountUnlinkedLegacyQuoteClients(ctx, user.ID, legacyPlaceholderClientNames(loc))
	if err != nil {
		app.logger.WarnContext(ctx, "Failed to count unlinked legacy quote clients", slog.Any("error", err))
		unlinkedCount = 0
	}

	showNewForm := r.URL.Query().Get("new") == "1" || (errorMsg != "" && editClient == nil)

	data := ClientsPageData{
		BasePageData:        app.basePageData(r, loc, user),
		Clients:             clients,
		EditClient:          editClient,
		ShowNewForm:         showNewForm,
		SearchQuery:         searchQuery,
		UnlinkedLegacyCount: unlinkedCount,
		Error:               errorMsg,
		Message:             r.URL.Query().Get("message"),
	}
	app.render(w, r, "clients.html", data)
}

func (app *Application) createClientHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/clients") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	c := readClientForm(r)
	if c.CompanyName == "" {
		redirectFlash(w, r, "error", "/clients?new=1", loc.T("clients.error_name_required"))
		return
	}

	id, err := app.store.CreateClient(ctx, user.ID, c)
	if err != nil {
		if errors.Is(err, store.ErrClientNameRequired) {
			redirectFlash(w, r, "error", "/clients?new=1", loc.T("clients.error_name_required"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to create client", slog.Any("error", err))
		redirectFlash(w, r, "error", "/clients?new=1", loc.T("clients.error_create_failed"))
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionCreateClient, c.CompanyName); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}
	app.logger.InfoContext(ctx, "Client created", slog.Int64("clientID", id), slog.String("companyName", c.CompanyName))
	redirectFlash(w, r, "message", "/clients", loc.Tf("clients.created", c.CompanyName))
}

func (app *Application) updateClientHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/clients") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	clientID, err := parseFormID(r, "client_id")
	if err != nil {
		redirectFlash(w, r, "error", "/clients", loc.T("clients.error_invalid_id"))
		return
	}

	c := readClientForm(r)
	c.ID = clientID
	if c.CompanyName == "" {
		redirectFlash(w, r, "error", "/clients?edit="+strconv.Itoa(clientID), loc.T("clients.error_name_required"))
		return
	}

	if err := app.store.UpdateClient(ctx, user.ID, c); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", "/clients", loc.T("clients.error_not_found"))
			return
		}
		if errors.Is(err, store.ErrClientNameRequired) {
			redirectFlash(w, r, "error", "/clients?edit="+strconv.Itoa(clientID), loc.T("clients.error_name_required"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to update client", slog.Int("clientID", clientID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/clients?edit="+strconv.Itoa(clientID), loc.T("clients.error_update_failed"))
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionUpdateClient, c.CompanyName); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}
	app.logger.InfoContext(ctx, "Client updated", slog.Int("clientID", clientID))
	redirectFlash(w, r, "message", "/clients", loc.Tf("clients.updated", c.CompanyName))
}

func (app *Application) deleteClientHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/clients") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	clientID, err := parseFormID(r, "client_id")
	if err != nil {
		redirectFlash(w, r, "error", "/clients", loc.T("clients.error_invalid_id"))
		return
	}

	client, err := app.store.GetClient(ctx, user.ID, clientID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", "/clients", loc.T("clients.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to look up client for delete", slog.Int("clientID", clientID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/clients", loc.T("clients.error_delete_failed"))
		return
	}

	if err := app.store.DeleteClient(ctx, user.ID, clientID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", "/clients", loc.T("clients.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to delete client", slog.Int("clientID", clientID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/clients", loc.T("clients.error_delete_failed"))
		return
	}

	if err := app.store.LogActivity(ctx, user.ID, model.ActionDeleteClient, client.CompanyName); err != nil {
		app.logger.WarnContext(ctx, "activity log failed", "err", err)
	}
	app.logger.InfoContext(ctx, "Client deleted", slog.Int("clientID", clientID))
	redirectFlash(w, r, "message", "/clients", loc.Tf("clients.deleted", client.CompanyName))
}

func (app *Application) startQuoteForClientHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/clients") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	clientID, err := parseFormID(r, "client_id")
	if err != nil {
		redirectFlash(w, r, "error", "/clients", loc.T("clients.error_invalid_id"))
		return
	}

	client, err := app.store.GetClient(ctx, user.ID, clientID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			redirectFlash(w, r, "error", "/clients", loc.T("clients.error_not_found"))
			return
		}
		app.logger.ErrorContext(ctx, "Failed to fetch client for starting quote", slog.Int("clientID", clientID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/clients", loc.T("clients.error_not_found"))
		return
	}

	if err := app.store.SetDraftClient(ctx, user.ID, client.Snapshot()); err != nil {
		app.logger.ErrorContext(ctx, "Failed to prefill draft client", slog.Int("clientID", clientID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/clients", loc.T("clients.error_start_quote_failed"))
		return
	}

	http.Redirect(w, r, "/new", http.StatusSeeOther)
}

func (app *Application) importLegacyClientsHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/clients") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	created, linked, err := app.store.ImportClientsFromLegacyQuotesTx(ctx, user.ID, legacyPlaceholderClientNames(loc))
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to import clients from legacy quotes", slog.Any("error", err))
		redirectFlash(w, r, "error", "/clients", loc.T("clients.error_import_failed"))
		return
	}

	if created == 0 && linked == 0 {
		redirectFlash(w, r, "message", "/clients", loc.T("clients.import_none"))
		return
	}
	redirectFlash(w, r, "message", "/clients", loc.Tf("clients.imported", created, linked))
}
