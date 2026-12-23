package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestSQLiteDSN(t *testing.T) {
	dsn := SQLiteDSN("/tmp/test.db")
	if !strings.Contains(dsn, "_foreign_keys=on") || !strings.Contains(dsn, "_journal_mode=WAL") || !strings.Contains(dsn, "_busy_timeout=5000") {
		t.Errorf("unexpected SQLiteDSN: %q", dsn)
	}

	dsnWithQuery := SQLiteDSN("/tmp/test.db?mode=rwc")
	if !strings.Contains(dsnWithQuery, "mode=rwc&_foreign_keys=on") {
		t.Errorf("unexpected SQLiteDSN with existing query: %q", dsnWithQuery)
	}
}

func TestSQLiteDSN_EnablesForeignKeys(t *testing.T) {
	db, err := sql.Open("sqlite3", SQLiteDSN(filepath.Join(t.TempDir(), "fk.db")))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = db.Close() }()

	var enabled int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil {
		t.Fatalf("query PRAGMA foreign_keys: %v", err)
	}
	if enabled != 1 {
		t.Errorf("PRAGMA foreign_keys = %d, want 1", enabled)
	}
}

func TestDefaultSettings(t *testing.T) {
	ds := DefaultSettings()
	if ds["quote_footer"] != "Dziękujemy za zaufanie. Zapraszamy do współpracy." {
		t.Errorf("unexpected quote_footer: %q", ds["quote_footer"])
	}
	if _, ok := ds["client_company_name"]; ok {
		t.Errorf("legacy client_company_name should not be in DefaultSettings: %q", ds["client_company_name"])
	}
	if _, ok := ds["your_company_name"]; !ok {
		t.Error("missing your_company_name key")
	}
}
