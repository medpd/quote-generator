package server

import (
	"encoding/gob"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"github.com/gorilla/sessions"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
	"github.com/medpd/quote-generator/web"
)

// Application holds the HTTP server dependencies and handlers.
type Application struct {
	logger      *slog.Logger
	store       *store.SQLiteRecordStore
	templates   *template.Template
	sessions    *sessions.CookieStore
	authLimiter *authRateLimiter
	loc         *time.Location
}

// New constructs an initialized Application with embedded templates, session store, and rate limiter.
func New(logger *slog.Logger, recordStore *store.SQLiteRecordStore, loc *time.Location) (*Application, error) {
	if loc == nil {
		loc = time.UTC
	}

	gob.Register(&model.User{})

	tmpl, err := template.New("").Funcs(templateFuncs(loc)).ParseFS(web.TemplatesFS, "templates/*.html", "templates/partials/*.html")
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
	}, nil
}

// Handler returns the root HTTP handler with all routes and middleware wired.
func (app *Application) Handler() http.Handler {
	return app.routes()
}
