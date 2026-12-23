package server

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
)

func (app *Application) adminHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	user := currentUser(r)
	loc := app.localizer(r)
	data := AdminPageData{
		BasePageData: app.basePageData(r, loc, user),
	}
	app.render(w, r, "admin.html", data)
}

func (app *Application) adminUsersHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	users, err := app.store.GetAllUsers(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to get all users", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	registrationOpen, err := app.store.IsRegistrationOpen(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to check registration status", slog.Any("error", err))
		registrationOpen = false
	}

	data := AdminUsersData{
		BasePageData:     app.basePageData(r, loc, user),
		Users:            users,
		Error:            r.URL.Query().Get("error"),
		Message:          r.URL.Query().Get("message"),
		RegistrationOpen: registrationOpen,
	}

	app.render(w, r, "admin_users.html", data)
}

func (app *Application) adminDeleteUserHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	loc := app.localizer(r)
	if !requirePost(w, r, "/admin/users") {
		return
	}

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_invalid_id"))
		return
	}

	loggedInUser := currentUser(r)
	if loggedInUser.ID == userID {
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_cannot_delete_self"))
		return
	}

	err = app.store.DeleteUser(ctx, userID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to delete user", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_delete_failed"))
		return
	}

	redirectFlash(w, r, "message", "/admin/users", loc.T("admin_users.deleted"))
}

func (app *Application) adminResetPasswordHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()
	loc := app.localizer(r)

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_invalid_id"))
		return
	}

	newPassword := r.FormValue("new_password")
	if msg := validatePasswordForLocale(newPassword, loc); msg != "" {
		redirectFlash(w, r, "error", "/admin/users", msg)
		return
	}

	err = app.store.SetUserPassword(ctx, userID, newPassword)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to reset password", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_reset_failed"))
		return
	}

	redirectFlash(w, r, "message", "/admin/users", loc.T("admin_users.password_reset"))
}

func (app *Application) adminCreateUserHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	switch r.Method {
	case http.MethodGet:
		data := AdminPageData{
			BasePageData: app.basePageData(r, loc, user),
			Error:        r.URL.Query().Get("error"),
			Message:      r.URL.Query().Get("message"),
		}
		app.render(w, r, "admin_create_user.html", data)
	case http.MethodPost:
		email := model.NormalizeEmail(r.FormValue("email"))
		password := r.FormValue("password")
		isAdmin := r.FormValue("is_admin") == "on"

		if email == "" || password == "" {
			redirectFlash(w, r, "error", "/admin/users/create", loc.T("auth.error_email_password_required"))
			return
		}

		if msg := validatePasswordForLocale(password, loc); msg != "" {
			redirectFlash(w, r, "error", "/admin/users/create", msg)
			return
		}

		if err := app.store.CreateUserAdmin(ctx, email, password, isAdmin); err != nil {
			app.logger.ErrorContext(ctx, "Admin failed to create user", slog.Any("error", err))
			if errors.Is(err, store.ErrEmailExists) {
				redirectFlash(w, r, "error", "/admin/users/create", loc.T("auth.error_email_exists"))
				return
			}
			redirectFlash(w, r, "error", "/admin/users/create", loc.T("admin_create.error_failed"))
			return
		}

		created, err := app.store.GetUserByEmail(ctx, email)
		if err != nil {
			app.logger.ErrorContext(ctx, "Could not retrieve user after admin creation", slog.Any("error", err))
		} else {
			app.store.SeedSettings(ctx, created.ID, app.defaultSettingsOverrides(loc))
		}

		redirectFlash(w, r, "message", "/admin/users", loc.T("admin_create.created"))
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (app *Application) adminAllQuotesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	quotes, err := app.store.GetAllQuotesAdmin(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to get all quotes", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	data := AdminQuotesData{
		BasePageData: app.basePageData(r, loc, user),
		Quotes:       quotes,
		Error:        r.URL.Query().Get("error"),
		Message:      r.URL.Query().Get("message"),
	}

	app.render(w, r, "admin_quotes.html", data)
}

func (app *Application) adminImportQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)
	loc := app.localizer(r)

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/admin/quotes", loc.T("quotes.error_invalid_id"))
		return
	}

	newQuoteID, err := app.store.CopyQuote(ctx, quoteID, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to import quote", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/quotes", loc.T("admin_quotes.error_import_failed"))
		return
	}

	app.logger.InfoContext(ctx, "Admin imported quote", slog.Int("originalQuoteID", quoteID), slog.Int64("newQuoteID", newQuoteID), slog.Int("adminID", user.ID))
	redirectFlash(w, r, "message", "/admin/quotes", loc.T("admin_quotes.imported"))
}

func (app *Application) adminToggleAdminHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()
	loc := app.localizer(r)

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_invalid_id"))
		return
	}

	loggedInUser := currentUser(r)
	if loggedInUser.ID == userID {
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_cannot_toggle_self"))
		return
	}

	userToUpdate, err := app.store.GetUserByID(ctx, userID)
	if err != nil {
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_not_found"))
		return
	}

	userToUpdate.IsAdmin = !userToUpdate.IsAdmin

	err = app.store.UpdateUserAdmin(ctx, *userToUpdate)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to toggle admin status", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_update_failed"))
		return
	}

	redirectFlash(w, r, "message", "/admin/users", loc.T("admin_users.admin_updated"))
}

func (app *Application) adminToggleRegistrationHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()
	loc := app.localizer(r)

	open := r.FormValue("registration_open") == "on"
	err := app.store.SetRegistrationOpen(ctx, open)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to toggle registration", slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/users", loc.T("admin_users.error_registration_failed"))
		return
	}

	msg := loc.T("admin_users.registration_disabled_msg")
	if open {
		msg = loc.T("admin_users.registration_enabled_msg")
	}
	redirectFlash(w, r, "message", "/admin/users", msg)
}
