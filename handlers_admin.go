package main

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/medpd/quote-generator/internal/model"
)

func (app *Application) adminHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	user := currentUser(r)
	data := AdminPageData{
		IsAuthenticated: true,
		IsAdmin:         user.IsAdmin,
	}
	app.render(w, r, "admin.html", data)
}

func (app *Application) adminUsersHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)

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
		IsAuthenticated:  true,
		IsAdmin:          user.IsAdmin,
		Users:            users,
		Error:            r.URL.Query().Get("error"),
		Message:          r.URL.Query().Get("message"),
		RegistrationOpen: registrationOpen,
	}

	app.render(w, r, "admin_users.html", data)
}

func (app *Application) adminDeleteUserHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !requirePost(w, r, "/admin/users") {
		return
	}

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", "/admin/users", "Nieprawidłowe ID użytkownika")
		return
	}

	loggedInUser := currentUser(r)
	if loggedInUser.ID == userID {
		redirectFlash(w, r, "error", "/admin/users", "Nie możesz usunąć własnego konta")
		return
	}

	err = app.store.DeleteUser(ctx, userID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to delete user", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/users", "Nie udało się usunąć użytkownika")
		return
	}

	redirectFlash(w, r, "message", "/admin/users", "Użytkownik został usunięty")
}

func (app *Application) adminResetPasswordHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", "/admin/users", "Nieprawidłowe ID użytkownika")
		return
	}

	newPassword := r.FormValue("new_password")
	if msg := validatePassword(newPassword); msg != "" {
		redirectFlash(w, r, "error", "/admin/users", msg)
		return
	}

	err = app.store.SetUserPassword(ctx, userID, newPassword)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to reset password", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/users", "Nie udało się zresetować hasła")
		return
	}

	redirectFlash(w, r, "message", "/admin/users", "Hasło zostało zresetowane")
}

func (app *Application) adminCreateUserHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)

	switch r.Method {
	case http.MethodGet:
		data := AdminPageData{
			IsAuthenticated: true,
			IsAdmin:         user.IsAdmin,
			Error:           r.URL.Query().Get("error"),
			Message:         r.URL.Query().Get("message"),
		}
		app.render(w, r, "admin_create_user.html", data)
	case http.MethodPost:
		email := model.NormalizeEmail(r.FormValue("email"))
		password := r.FormValue("password")
		isAdmin := r.FormValue("is_admin") == "on"

		if email == "" || password == "" {
			redirectFlash(w, r, "error", "/admin/users/create", "Adres e-mail i hasło są wymagane")
			return
		}

		if msg := validatePassword(password); msg != "" {
			redirectFlash(w, r, "error", "/admin/users/create", msg)
			return
		}

		if err := app.store.CreateUserAdmin(ctx, email, password, isAdmin); err != nil {
			app.logger.ErrorContext(ctx, "Admin failed to create user", slog.Any("error", err))
			if strings.Contains(err.Error(), "UNIQUE") {
				redirectFlash(w, r, "error", "/admin/users/create", "Konto o podanym adresie e-mail już istnieje")
				return
			}
			redirectFlash(w, r, "error", "/admin/users/create", "Nie udało się utworzyć użytkownika")
			return
		}

		created, err := app.store.GetUserByEmail(ctx, email)
		if err != nil {
			app.logger.ErrorContext(ctx, "Could not retrieve user after admin creation", slog.Any("error", err))
		} else {
			seedDefaultSettings(ctx, app.store, app.logger, created.ID)
		}

		redirectFlash(w, r, "message", "/admin/users", "Użytkownik został utworzony")
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (app *Application) adminAllQuotesHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := currentUser(r)

	quotes, err := app.store.GetAllQuotesAdmin(ctx)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to get all quotes", slog.Any("error", err))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	data := AdminQuotesData{
		IsAuthenticated: true,
		IsAdmin:         user.IsAdmin,
		Quotes:          quotes,
		Error:           r.URL.Query().Get("error"),
		Message:         r.URL.Query().Get("message"),
	}

	app.render(w, r, "admin_quotes.html", data)
}

func (app *Application) adminImportQuoteHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/quotes") {
		return
	}
	ctx := r.Context()
	user := currentUser(r)

	quoteID, err := parseFormID(r, "quote_id")
	if err != nil {
		redirectFlash(w, r, "error", "/admin/quotes", "Nieprawidłowe ID oferty")
		return
	}

	newQuoteID, err := app.store.CopyQuote(ctx, quoteID, user.ID)
	if err != nil {
		app.logger.ErrorContext(ctx, "Admin failed to import quote", slog.Int("quoteID", quoteID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/quotes", "Nie udało się zaimportować oferty")
		return
	}

	app.logger.InfoContext(ctx, "Admin imported quote", slog.Int("originalQuoteID", quoteID), slog.Int64("newQuoteID", newQuoteID), slog.Int("adminID", user.ID))
	redirectFlash(w, r, "message", "/admin/quotes", "Oferta została zaimportowana")
}

func (app *Application) adminToggleAdminHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()

	userID, err := parseFormID(r, "user_id")
	if err != nil {
		redirectFlash(w, r, "error", "/admin/users", "Nieprawidłowe ID użytkownika")
		return
	}

	loggedInUser := currentUser(r)
	if loggedInUser.ID == userID {
		redirectFlash(w, r, "error", "/admin/users", "Nie możesz zmienić własnych uprawnień administratora")
		return
	}

	userToUpdate, err := app.store.GetUserByID(ctx, userID)
	if err != nil {
		redirectFlash(w, r, "error", "/admin/users", "Nie znaleziono użytkownika")
		return
	}

	userToUpdate.IsAdmin = !userToUpdate.IsAdmin

	err = app.store.UpdateUserAdmin(ctx, *userToUpdate)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to toggle admin status", slog.Int("userID", userID), slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/users", "Nie udało się zaktualizować użytkownika")
		return
	}

	redirectFlash(w, r, "message", "/admin/users", "Uprawnienia administratora zostały zaktualizowane")
}

func (app *Application) adminToggleRegistrationHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/admin/users") {
		return
	}
	ctx := r.Context()

	open := r.FormValue("registration_open") == "on"
	err := app.store.SetRegistrationOpen(ctx, open)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to toggle registration", slog.Any("error", err))
		redirectFlash(w, r, "error", "/admin/users", "Nie udało się zmienić statusu rejestracji")
		return
	}

	msg := "Rejestracja została wyłączona"
	if open {
		msg = "Rejestracja została włączona"
	}
	redirectFlash(w, r, "message", "/admin/users", msg)
}
