package main

import (
	"log/slog"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/medpd/quote-generator/internal/model"
)

func (app *Application) loginHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		app.render(w, r, "login.html", nil)
	case http.MethodPost:
		email := model.NormalizeEmail(r.FormValue("email"))
		password := r.FormValue("password")

		user, err := app.store.GetUserByEmail(r.Context(), email)
		if err != nil {
			app.render(w, r, "login.html", map[string]string{"Error": "Nieprawidłowy adres e-mail lub hasło"})
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
			app.render(w, r, "login.html", map[string]string{"Error": "Nieprawidłowy adres e-mail lub hasło"})
			return
		}

		session, _ := app.sessions.Get(r, "session-name")
		delete(session.Values, "user")
		session.Values["user_id"] = user.ID
		if err := session.Save(r, w); err != nil {
			app.logger.Error("Failed to save session after login", slog.Any("error", err))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/", http.StatusFound)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (app *Application) signupHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		app.render(w, r, "signup.html", nil)
	case http.MethodPost:
		email := model.NormalizeEmail(r.FormValue("email"))
		password := r.FormValue("password")

		if email == "" || password == "" {
			app.render(w, r, "signup.html", map[string]string{"Error": "Adres e-mail i hasło są wymagane"})
			return
		}

		if msg := validatePassword(password); msg != "" {
			app.render(w, r, "signup.html", map[string]string{"Error": msg})
			return
		}

		regOpen, regErr := app.store.IsRegistrationOpen(r.Context())
		if regErr != nil {
			app.logger.Error("Failed to check registration status", slog.Any("error", regErr))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		if !regOpen {
			app.render(w, r, "signup.html", map[string]string{"Error": "Rejestracja jest obecnie wyłączona przez administratora"})
			return
		}

		if err := app.store.CreateUser(r.Context(), email, password); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				app.render(w, r, "signup.html", map[string]string{"Error": "Konto o podanym adresie e-mail już istnieje"})
				return
			}
			app.logger.Error("Failed to create user during signup", slog.Any("error", err))
			app.render(w, r, "signup.html", map[string]string{"Error": "Nie udało się utworzyć konta"})
			return
		}

		user, err := app.store.GetUserByEmail(r.Context(), email)
		if err != nil {
			app.logger.Error("Could not retrieve user after signup", slog.Any("error", err))
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		seedDefaultSettings(r.Context(), app.store, app.logger, user.ID)

		http.Redirect(w, r, "/login", http.StatusFound)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (app *Application) logoutHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/") {
		return
	}
	session, _ := app.sessions.Get(r, "session-name")
	delete(session.Values, "user")
	delete(session.Values, "user_id")
	session.Options.MaxAge = -1
	if err := session.Save(r, w); err != nil {
		app.logger.Error("Failed to save session after logout", slog.Any("error", err))
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}
