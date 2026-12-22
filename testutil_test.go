package main

import (
	"context"
	"database/sql"
	"encoding/gob"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/web"
)

func init() {
	gob.Register(&model.User{})
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func newTestDB(t *testing.T) *SQLiteRecordStore {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatalf("enable foreign keys: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	store := NewSQLiteRecordStore(db, logger)

	if err := store.Init(context.Background()); err != nil {
		t.Fatalf("init store: %v", err)
	}

	return store
}

func seedUser(t *testing.T, store *SQLiteRecordStore, email, password string, admin bool) *model.User {
	t.Helper()
	var err error
	if admin {
		err = store.CreateUserAdmin(context.Background(), email, password, true)
	} else {
		err = store.CreateUser(context.Background(), email, password)
	}
	if err != nil {
		t.Fatalf("seed user %s: %v", email, err)
	}
	u, err := store.GetUserByEmail(context.Background(), email)
	if err != nil {
		t.Fatalf("get seeded user %s: %v", email, err)
	}
	return u
}

func seedRecord(t *testing.T, store *SQLiteRecordStore, userID int, name, value string, quantity int, markup string) int64 {
	t.Helper()
	id, err := store.Create(context.Background(), userID, name, value, quantity, markup, "", "")
	if err != nil {
		t.Fatalf("seed record: %v", err)
	}
	return id
}

func seedQuote(t *testing.T, store *SQLiteRecordStore, userID int, name string, items []model.DBRecord) int64 {
	t.Helper()
	id, err := store.createQuoteWithItemsTx(context.Background(), userID, name, "TestClient", model.GenerateQuoteNumber(userID, warsawLoc), 100.0, 123.0, 20.0, items)
	if err != nil {
		t.Fatalf("seed quote: %v", err)
	}
	return id
}

func loadTestTemplates(t *testing.T) *template.Template {
	t.Helper()
	tmpl, err := template.New("").Funcs(templateFuncs()).ParseFS(web.TemplatesFS, "templates/*.html", "templates/partials/*.html")
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	return tmpl
}

func newTestServer(t *testing.T) (*Application, *SQLiteRecordStore) {
	t.Helper()
	store := newTestDB(t)
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	tmpl := loadTestTemplates(t)
	cookieStore := newCookieStore(logger)

	app := &Application{
		logger:    logger,
		store:     store,
		templates: tmpl,
		sessions:  cookieStore,
	}
	return app, store
}

func attachSession(req *http.Request, app *Application, user *model.User) {
	session, err := app.sessions.Get(req, "session-name")
	if err != nil {
		panic(err)
	}
	session.Values["user_id"] = user.ID
	w := httptest.NewRecorder()
	if err := session.Save(req, w); err != nil {
		panic(err)
	}
	for _, cookie := range w.Result().Cookies() {
		req.AddCookie(cookie)
	}
}
