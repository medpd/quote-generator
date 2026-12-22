package main

import (
	"context"
	"database/sql"
	"encoding/gob"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func init() {
	gob.Register(&User{})
}

func newTestDB(t *testing.T) *SQLiteRecordStore {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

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

func seedUser(t *testing.T, store *SQLiteRecordStore, email, password string, admin bool) *User {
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

func seedQuote(t *testing.T, store *SQLiteRecordStore, userID int, name string, items []DBRecord) int64 {
	t.Helper()
	id, err := store.createQuoteWithItemsTx(context.Background(), userID, name, "TestClient", generateQuoteNumber(userID), 100.0, 123.0, 20.0, items)
	if err != nil {
		t.Fatalf("seed quote: %v", err)
	}
	return id
}

func loadTestTemplates(t *testing.T) *template.Template {
	t.Helper()
	tmpl, err := template.New("").Funcs(templateFuncs()).ParseFS(templatesFS, "*.html")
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

func loginAs(t *testing.T, app *Application, user *User) *http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	session, err := app.sessions.Get(req, "session-name")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.Values["user_id"] = user.ID
	if err := session.Save(req, w); err != nil {
		t.Fatalf("save session: %v", err)
	}

	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "session-name" {
			return cookie
		}
	}
	t.Fatal("no session cookie found")
	return nil
}

func newRequest(method, path string) *http.Request {
	return httptest.NewRequest(method, path, nil)
}

func newFormRequest(method, path string, formValues map[string]string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	vals := make(map[string][]string)
	for k, v := range formValues {
		vals[k] = []string{v}
	}
	req.Form = vals
	return req
}

func attachSession(req *http.Request, app *Application, user *User) {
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
