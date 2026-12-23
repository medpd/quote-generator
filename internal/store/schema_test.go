package store

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/medpd/quote-generator/internal/model"
)

func TestInitCreatesTables(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	tables := []string{"users", "records", "settings", "quotes", "quote_items", "quote_versions", "quote_version_items", "draft_meta", "app_settings", "activity_log", "quote_shares", "clients"}
	for _, table := range tables {
		var count int
		err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count)
		if err != nil {
			t.Fatalf("query sqlite_master for %s: %v", table, err)
		}
		if count != 1 {
			t.Errorf("table %s not found in sqlite_master", table)
		}
	}
}

func TestInitCreatesIndex(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	for _, idx := range []string{"idx_activity_log_user", "idx_quotes_quote_number", "idx_quote_shares_recipient", "idx_quote_shares_quote", "idx_clients_user_name", "idx_quotes_user_client"} {
		var count int
		err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name=?", idx).Scan(&count)
		if err != nil {
			t.Fatalf("query index %s: %v", idx, err)
		}
		if count != 1 {
			t.Errorf("%s index not found", idx)
		}
	}
}

func TestInitIdempotent(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	if err := store.Init(ctx); err != nil {
		t.Errorf("second Init() failed: %v", err)
	}
	if err := store.Init(ctx); err != nil {
		t.Errorf("third Init() failed: %v", err)
	}

	var version int
	if err := store.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != latestSchemaVersion {
		t.Errorf("user_version = %d, want %d", version, latestSchemaVersion)
	}
}

func TestMigrationFromLegacyV1Schema(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatalf("enable foreign keys: %v", err)
	}

	ctx := context.Background()
	legacyDDL := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL);`,
		`CREATE TABLE records (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL, name TEXT, value TEXT, quantity INTEGER NOT NULL DEFAULT 1, markup TEXT NOT NULL DEFAULT '0.0', comments TEXT);`,
		`CREATE TABLE settings (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL, key TEXT NOT NULL, value TEXT NOT NULL, UNIQUE(user_id, key));`,
		`CREATE TABLE quotes (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL, name TEXT NOT NULL, client_company_name TEXT, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, total_value REAL, total_value_with_vat REAL, total_markup REAL DEFAULT 0.0);`,
		`CREATE TABLE quote_items (id INTEGER PRIMARY KEY AUTOINCREMENT, quote_id INTEGER NOT NULL, name TEXT, value TEXT, quantity INTEGER NOT NULL DEFAULT 1, markup TEXT NOT NULL DEFAULT '0.0', comments TEXT);`,
		`INSERT INTO users (id, email, password_hash) VALUES (1, 'legacy@example.com', 'hash');`,
		`INSERT INTO users (id, email, password_hash) VALUES (2, 'peer@example.com', 'hash');`,
		`INSERT INTO settings (user_id, key, value) VALUES (1, 'client_company_name', 'Nazwa Firmy Klienta');`,
		`INSERT INTO settings (user_id, key, value) VALUES (1, 'your_company_name', 'Legacy Seller');`,
		`INSERT INTO quotes (id, user_id, name, client_company_name, created_at, total_value, total_value_with_vat, total_markup) VALUES (10, 1, 'Old Quote', 'Stary Klient', '2025-01-10 12:00:00', 100.0, 123.0, 10.0);`,
		`INSERT INTO quotes (id, user_id, name, client_company_name, created_at, total_value, total_value_with_vat, total_markup) VALUES (11, 1, 'Null Client Quote', NULL, '2025-01-11 12:00:00', 50.0, 61.5, 0.0);`,
		`INSERT INTO quote_items (quote_id, name, value, quantity, markup, comments) VALUES (10, 'Legacy Item', '100.00', 1, '10.00', 'kept');`,
	}
	for _, stmt := range legacyDDL {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("exec legacy ddl [%s]: %v", stmt, err)
		}
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	s := NewSQLiteRecordStore(db, logger, time.UTC)
	if err := s.Init(ctx); err != nil {
		t.Fatalf("Init on legacy DB failed: %v", err)
	}

	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != latestSchemaVersion {
		t.Fatalf("user_version = %d, want %d", version, latestSchemaVersion)
	}

	fkRows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		t.Fatalf("foreign_key_check: %v", err)
	}
	defer func() { _ = fkRows.Close() }()
	if fkRows.Next() {
		t.Fatalf("PRAGMA foreign_key_check returned violations")
	}

	// Obsolete setting removed, active setting preserved.
	if val, _ := s.GetSetting(ctx, "client_company_name", 1); val != "" {
		t.Errorf("expected obsolete client_company_name setting to be deleted, got %q", val)
	}
	if val, _ := s.GetSetting(ctx, "your_company_name", 1); val != "Legacy Seller" {
		t.Errorf("expected your_company_name preserved, got %q", val)
	}

	// Old quotes normalized and backfilled into quote_versions + quote_version_items.
	q10, err := s.GetQuote(ctx, 10, 1)
	if err != nil {
		t.Fatalf("GetQuote(10): %v", err)
	}
	if q10.ClientID != nil || q10.ClientCompanyName != "Stary Klient" || q10.Status != model.QuoteStatusActive || q10.Version != 1 || q10.VATRate != 23 {
		t.Errorf("unexpected migrated quote 10: %+v", q10)
	}
	q11, err := s.GetQuote(ctx, 11, 1)
	if err != nil {
		t.Fatalf("GetQuote(11): %v", err)
	}
	if q11.ClientCompanyName != "" {
		t.Errorf("expected NULL client_company_name normalized to empty, got %q", q11.ClientCompanyName)
	}

	// Admin listing must include NULL-origin row without skipping.
	allAdmin, err := s.GetAllQuotesAdmin(ctx)
	if err != nil || len(allAdmin) != 2 {
		t.Fatalf("GetAllQuotesAdmin = %d rows, err=%v; want 2", len(allAdmin), err)
	}

	// Backfilled v1 snapshot and items exist directly in quote_versions / quote_version_items.
	qv, vItems, err := s.GetQuoteVersionItems(ctx, 10, 1, 1)
	if err != nil {
		t.Fatalf("GetQuoteVersionItems(10, 1): %v", err)
	}
	if qv.ClientCompanyName != "Stary Klient" || len(vItems) != 1 || vItems[0].Name != "Legacy Item" {
		t.Errorf("unexpected backfilled v1 snapshot: qv=%+v items=%+v", qv, vItems)
	}

	// Old quote can be versioned to v2 with description & link, copied, and shared without regressions.
	newVer, err := s.SaveNewQuoteVersionTx(ctx, 10, QuoteSaveInput{
		UserID:      1,
		Name:        "Old Quote",
		Client:      model.ClientSnapshot{CompanyName: "Stary Klient", VatID: "PL1234567890"},
		VATRate:     23,
		TotalValue:  200,
		TotalVAT:    246,
		TotalMarkup: 20,
		Items:       []model.DBRecord{{Name: "V2 Item", Value: "200.00", Quantity: 1, Markup: "0.00", Description: "Opis v2", Link: "https://example.com/v2"}},
	})
	if err != nil || newVer != 2 {
		t.Fatalf("SaveNewQuoteVersionTx on legacy quote: ver=%d err=%v", newVer, err)
	}
	_, v2Items, err := s.GetQuoteVersionItems(ctx, 10, 2, 1)
	if err != nil || len(v2Items) != 1 || v2Items[0].Description != "Opis v2" || v2Items[0].Link != "https://example.com/v2" {
		t.Fatalf("expected v2 description/link persisted, got items=%+v err=%v", v2Items, err)
	}
	versions, err := s.GetQuoteVersions(ctx, 10, 1)
	if err != nil || len(versions) != 2 {
		t.Fatalf("expected 2 versions after saving v2, got %d (err=%v)", len(versions), err)
	}
	if _, err := s.CopyQuote(ctx, 10, 1); err != nil {
		t.Fatalf("CopyQuote on legacy quote failed: %v", err)
	}
	if _, err := s.ShareQuote(ctx, 10, 1, 2, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote on legacy quote failed: %v", err)
	}

	// Verify v3 columns exist on all item tables.
	for _, tbl := range []string{"records", "quote_items", "quote_version_items"} {
		for _, col := range []string{"description", "link"} {
			var found int
			rows, qErr := db.QueryContext(ctx, "PRAGMA table_info("+tbl+")")
			if qErr != nil {
				t.Fatalf("PRAGMA table_info(%s): %v", tbl, qErr)
			}
			for rows.Next() {
				var cid, notNull, pk int
				var name, colType string
				var def sql.NullString
				if sErr := rows.Scan(&cid, &name, &colType, &notNull, &def, &pk); sErr != nil {
					_ = rows.Close()
					t.Fatalf("scan table_info(%s): %v", tbl, sErr)
				}
				if name == col {
					found = 1
				}
			}
			_ = rows.Close()
			if found == 0 {
				t.Errorf("column %s.%s missing after migration", tbl, col)
			}
		}
	}

	// Running Init again must remain idempotent.
	if err := s.Init(ctx); err != nil {
		t.Fatalf("re-Init after migration failed: %v", err)
	}
}

func TestSeedDefaultAdmin(t *testing.T) {
	t.Setenv("DEFAULT_ADMIN_EMAIL", "")
	t.Setenv("DEFAULT_ADMIN_PASSWORD", "")

	store := newTestDB(t)
	ctx := context.Background()

	if err := store.SeedDefaultAdmin(ctx); err != nil {
		t.Fatalf("SeedDefaultAdmin: %v", err)
	}

	u, err := store.GetUserByEmail(ctx, "admin@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if !u.IsAdmin {
		t.Error("seeded admin should have IsAdmin=true")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("changeme")); err == nil {
		t.Error("seeded admin must not use hardcoded 'changeme' password when DEFAULT_ADMIN_PASSWORD is unset")
	}

	// Calling again should be idempotent
	if err := store.SeedDefaultAdmin(ctx); err != nil {
		t.Fatalf("SeedDefaultAdmin (second call): %v", err)
	}
}

func TestSeedDefaultAdmin_SkipsWhenAnotherAdminExists(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	if err := store.CreateUserAdmin(ctx, "realadmin@company.com", "strongpass", true); err != nil {
		t.Fatalf("CreateUserAdmin: %v", err)
	}

	if err := store.SeedDefaultAdmin(ctx); err != nil {
		t.Fatalf("SeedDefaultAdmin: %v", err)
	}

	if _, err := store.GetUserByEmail(ctx, "admin@example.com"); err == nil {
		t.Error("SeedDefaultAdmin should not recreate admin@example.com when another admin already exists")
	}
}
