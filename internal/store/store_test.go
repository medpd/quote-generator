package store

import (
	"strings"
	"testing"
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
