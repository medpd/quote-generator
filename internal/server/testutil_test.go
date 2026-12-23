package server

import (
	"context"
	"database/sql"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/medpd/quote-generator/internal/config"
	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/store"
	"github.com/medpd/quote-generator/web"
)

func testLocation() *time.Location {
	return config.LoadLocation("")
}

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func newTestDB(t *testing.T) *store.SQLiteRecordStore {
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
	s := store.NewSQLiteRecordStore(db, logger, testLocation())

	if err := s.Init(context.Background()); err != nil {
		t.Fatalf("init store: %v", err)
	}

	return s
}

func seedUser(t *testing.T, s *store.SQLiteRecordStore, email, password string, admin bool) *model.User {
	t.Helper()
	var err error
	if admin {
		err = s.CreateUserAdmin(context.Background(), email, password, true)
	} else {
		err = s.CreateUser(context.Background(), email, password)
	}
	if err != nil {
		t.Fatalf("seed user %s: %v", email, err)
	}
	u, err := s.GetUserByEmail(context.Background(), email)
	if err != nil {
		t.Fatalf("get seeded user %s: %v", email, err)
	}
	return u
}

func seedRecord(t *testing.T, s *store.SQLiteRecordStore, userID int, name, value string, quantity int, markup string) int64 {
	t.Helper()
	id, err := s.Create(context.Background(), userID, name, value, quantity, markup, "", "", "", "")
	if err != nil {
		t.Fatalf("seed record: %v", err)
	}
	return id
}

func seedQuote(t *testing.T, s *store.SQLiteRecordStore, userID int, name string, items []model.DBRecord) int64 {
	t.Helper()
	id, err := s.CreateQuoteTx(context.Background(), store.QuoteSaveInput{
		UserID:      userID,
		Name:        name,
		Client:      model.ClientSnapshot{CompanyName: "TestClient"},
		QuoteNumber: model.GenerateQuoteNumber(userID, testLocation()),
		VATRate:     model.DefaultVATRate,
		TotalValue:  100.0,
		TotalVAT:    123.0,
		TotalMarkup: 20.0,
		Items:       items,
	})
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

func newTestServer(t *testing.T) (*Application, *store.SQLiteRecordStore) {
	t.Helper()
	loc := testLocation()
	s := newTestDB(t)
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	tmpl := loadTestTemplates(t)
	cookieStore := newCookieStore(logger)

	app := &Application{
		logger:      logger,
		store:       s,
		templates:   tmpl,
		sessions:    cookieStore,
		loc:         loc,
		i18n:        i18n.Default(),
		defaultLang: i18n.DefaultLang,
	}
	return app, s
}

func attachSession(req *http.Request, app *Application, user *model.User) {
	session, err := app.sessions.Get(req, sessionName)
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
