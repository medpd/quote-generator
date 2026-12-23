package store

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestInitCreatesTables(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	tables := []string{"users", "records", "settings", "quotes", "quote_items", "quote_versions", "quote_version_items", "draft_meta", "app_settings", "activity_log", "quote_shares"}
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

	var count int
	err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_activity_log_user'").Scan(&count)
	if err != nil {
		t.Fatalf("query index: %v", err)
	}
	if count != 1 {
		t.Error("idx_activity_log_user index not found")
	}

	err = store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_quotes_quote_number'").Scan(&count)
	if err != nil {
		t.Fatalf("query quote_number index: %v", err)
	}
	if count != 1 {
		t.Error("idx_quotes_quote_number unique index not found")
	}

	for _, idx := range []string{"idx_quote_shares_recipient", "idx_quote_shares_quote"} {
		err = store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name=?", idx).Scan(&count)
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
