package store

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/medpd/quote-generator/internal/model"
)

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
	s := NewSQLiteRecordStore(db, logger, time.UTC)

	if err := s.Init(context.Background()); err != nil {
		t.Fatalf("init store: %v", err)
	}

	return s
}

func seedUser(t *testing.T, s *SQLiteRecordStore, email, password string, admin bool) *model.User {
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

func seedRecord(t *testing.T, s *SQLiteRecordStore, userID int, name, value string, quantity int, markup string) int64 {
	t.Helper()
	id, err := s.Create(context.Background(), userID, name, value, quantity, markup, "", "", "", "")
	if err != nil {
		t.Fatalf("seed record: %v", err)
	}
	return id
}

func seedQuote(t *testing.T, s *SQLiteRecordStore, userID int, name string, items []model.DBRecord) int64 {
	t.Helper()
	id, err := s.CreateQuoteTx(context.Background(), QuoteSaveInput{
		UserID:      userID,
		Name:        name,
		Client:      model.ClientSnapshot{CompanyName: "TestClient"},
		QuoteNumber: model.GenerateQuoteNumber(userID, time.UTC),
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
