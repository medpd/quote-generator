package server

import (
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/sessions"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
	"github.com/medpd/quote-generator/web"
)

const langCookieName = "lang"

// Application holds the HTTP server dependencies and handlers.
type Application struct {
	logger      *slog.Logger
	store       *store.SQLiteRecordStore
	templates   *template.Template
	sessions    *sessions.CookieStore
	authLimiter *authRateLimiter
	loc         *time.Location
	i18n        *i18n.Bundle
	defaultLang string
	version     string
}

// New constructs an initialized Application with embedded templates, session store, and rate limiter.
func New(logger *slog.Logger, recordStore *store.SQLiteRecordStore, loc *time.Location) (*Application, error) {
	if loc == nil {
		loc = time.UTC
	}
	logger = wrapLoggerWithRequestID(logger)

	tmpl, err := template.New("").Funcs(templateFuncs()).ParseFS(web.TemplatesFS, "templates/*.html", "templates/partials/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	return &Application{
		logger:      logger,
		store:       recordStore,
		templates:   tmpl,
		sessions:    newCookieStore(logger),
		authLimiter: newAuthRateLimiter(15, 5*time.Minute),
		loc:         loc,
		i18n:        i18n.Default(),
		defaultLang: i18n.DefaultLang,
		version:     "dev",
	}, nil
}

// SetVersion sets the application build version reported by /health.
func (app *Application) SetVersion(v string) {
	v = strings.TrimSpace(v)
	if v != "" {
		app.version = v
	}
}

func (app *Application) versionString() string {
	if app != nil && app.version != "" {
		return app.version
	}
	return "dev"
}

// SetDefaultLanguage sets the fallback language when no user setting, cookie, or Accept-Language matches.
func (app *Application) SetDefaultLanguage(lang string) {
	b := app.bundle()
	if b.IsSupported(lang) {
		app.defaultLang = b.Resolve(lang)
	}
}

func (app *Application) bundle() *i18n.Bundle {
	if app != nil && app.i18n != nil {
		return app.i18n
	}
	return i18n.Default()
}

func (app *Application) fallbackLang() string {
	b := app.bundle()
	if app != nil && b.IsSupported(app.defaultLang) {
		return app.defaultLang
	}
	return b.Resolve("")
}

func (app *Application) localizer(r *http.Request) *i18n.Localizer {
	b := app.bundle()
	if r != nil {
		if user := currentUser(r); user != nil && app.store != nil {
			if saved, err := app.store.GetSetting(r.Context(), "language", user.ID); err == nil && b.IsSupported(saved) {
				return b.Localizer(saved, app.loc)
			}
		}
		if c, err := r.Cookie(langCookieName); err == nil && b.IsSupported(c.Value) {
			return b.Localizer(c.Value, app.loc)
		}
		if matched, ok := b.MatchAcceptLanguage(r.Header.Get("Accept-Language")); ok {
			return b.Localizer(matched, app.loc)
		}
	}
	return b.Localizer(app.fallbackLang(), app.loc)
}

func (app *Application) setLangCookie(w http.ResponseWriter, lang string) {
	secure := app.sessions != nil && app.sessions.Options != nil && app.sessions.Options.Secure
	http.SetCookie(w, &http.Cookie{
		Name:     langCookieName,
		Value:    app.bundle().Resolve(lang),
		Path:     "/",
		MaxAge:   365 * 24 * 3600,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (app *Application) basePageData(r *http.Request, loc *i18n.Localizer, user *model.User) BasePageData {
	currentPath := "/"
	if r != nil && r.URL != nil {
		currentPath = safeRedirectPath(r.URL.RequestURI())
	}
	return BasePageData{
		L:               loc,
		Lang:            loc.Lang(),
		Languages:       app.bundle().SupportedLanguages(),
		CurrentPath:     currentPath,
		IsAuthenticated: user != nil,
		IsAdmin:         user != nil && user.IsAdmin,
	}
}

func (app *Application) defaultSettingsOverrides(loc *i18n.Localizer) map[string]string {
	return map[string]string{
		"language":              loc.Lang(),
		"quote_footer":          loc.T("settings.default_quote_footer"),
		"quote_payment_details": loc.T("settings.default_payment_details"),
	}
}

// Handler returns the root HTTP handler with all routes and middleware wired.
func (app *Application) Handler() http.Handler {
	return app.routes()
}
