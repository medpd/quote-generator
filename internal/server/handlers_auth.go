package server

import (
	"errors"
	"log/slog"
	"net/http"

	"golang.org/x/crypto/bcrypt"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
)

func (app *Application) loginHandler(w http.ResponseWriter, r *http.Request) {
	loc := app.localizer(r)
	switch r.Method {
	case http.MethodGet:
		app.render(w, r, "login.html", AuthPageData{
			BasePageData: app.basePageData(r, loc, nil),
		})
	case http.MethodPost:
		email := model.NormalizeEmail(r.FormValue("email"))
		password := r.FormValue("password")

		user, err := app.store.GetUserByEmail(r.Context(), email)
		if err != nil {
			// Burn the same bcrypt cost as a real comparison so response timing
			// does not reveal whether the email is registered.
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(password))
			app.render(w, r, "login.html", AuthPageData{
				BasePageData: app.basePageData(r, loc, nil),
				Error:        loc.T("auth.error_invalid_credentials"),
			})
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
			app.render(w, r, "login.html", AuthPageData{
				BasePageData: app.basePageData(r, loc, nil),
				Error:        loc.T("auth.error_invalid_credentials"),
			})
			return
		}

		session, _ := app.sessions.Get(r, sessionName)
		session.Values["user_id"] = user.ID
		if err := session.Save(r, w); err != nil {
			app.logger.Error("Failed to save session after login", slog.Any("error", err))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		if savedLang, err := app.store.GetSetting(r.Context(), "language", user.ID); err == nil && app.bundle().IsSupported(savedLang) {
			app.setLangCookie(w, savedLang)
		}

		http.Redirect(w, r, "/", http.StatusFound)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (app *Application) signupHandler(w http.ResponseWriter, r *http.Request) {
	loc := app.localizer(r)
	switch r.Method {
	case http.MethodGet:
		app.render(w, r, "signup.html", AuthPageData{
			BasePageData: app.basePageData(r, loc, nil),
		})
	case http.MethodPost:
		email := model.NormalizeEmail(r.FormValue("email"))
		password := r.FormValue("password")

		if email == "" || password == "" {
			app.render(w, r, "signup.html", AuthPageData{
				BasePageData: app.basePageData(r, loc, nil),
				Error:        loc.T("auth.error_email_password_required"),
			})
			return
		}

		if msg := validatePasswordForLocale(password, loc); msg != "" {
			app.render(w, r, "signup.html", AuthPageData{
				BasePageData: app.basePageData(r, loc, nil),
				Error:        msg,
			})
			return
		}

		regOpen, regErr := app.store.IsRegistrationOpen(r.Context())
		if regErr != nil {
			app.logger.Error("Failed to check registration status", slog.Any("error", regErr))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		if !regOpen {
			app.render(w, r, "signup.html", AuthPageData{
				BasePageData: app.basePageData(r, loc, nil),
				Error:        loc.T("auth.error_registration_closed"),
			})
			return
		}

		if err := app.store.CreateUser(r.Context(), email, password); err != nil {
			if errors.Is(err, store.ErrEmailExists) {
				app.render(w, r, "signup.html", AuthPageData{
					BasePageData: app.basePageData(r, loc, nil),
					Error:        loc.T("auth.error_email_exists"),
				})
				return
			}
			app.logger.Error("Failed to create user during signup", slog.Any("error", err))
			app.render(w, r, "signup.html", AuthPageData{
				BasePageData: app.basePageData(r, loc, nil),
				Error:        loc.T("auth.error_create_failed"),
			})
			return
		}

		user, err := app.store.GetUserByEmail(r.Context(), email)
		if err != nil {
			app.logger.Error("Could not retrieve user after signup", slog.Any("error", err))
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		app.store.SeedSettings(r.Context(), user.ID, app.defaultSettingsOverrides(loc))

		http.Redirect(w, r, "/login", http.StatusFound)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (app *Application) logoutHandler(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r, "/") {
		return
	}
	session, _ := app.sessions.Get(r, sessionName)
	delete(session.Values, "user_id")
	session.Options.MaxAge = -1
	if err := session.Save(r, w); err != nil {
		app.logger.Error("Failed to save session after logout", slog.Any("error", err))
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}
