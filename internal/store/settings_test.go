package store

import (
	"context"
	"testing"
)

func TestSetAndGetSetting(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "set@test.com", "pass", false)

	if err := store.SetSetting(ctx, "my_key", "my_value", u.ID); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	val, err := store.GetSetting(ctx, "my_key", u.ID)
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if val != "my_value" {
		t.Errorf("GetSetting() = %q, want my_value", val)
	}
}

func TestGetSettingDefault(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "def@test.com", "pass", false)

	val, err := store.GetSetting(ctx, "nonexistent_key", u.ID)
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if val != "" {
		t.Errorf("expected empty string for missing setting, got %q", val)
	}
}

func TestGetAllSettings(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "allset@test.com", "pass", false)

	if err := store.SetSetting(ctx, "key1", "val1", u.ID); err != nil {
		t.Fatalf("SetSetting key1: %v", err)
	}
	if err := store.SetSetting(ctx, "key2", "val2", u.ID); err != nil {
		t.Fatalf("SetSetting key2: %v", err)
	}

	settings, err := store.GetAllSettings(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetAllSettings: %v", err)
	}
	if settings["key1"] != "val1" || settings["key2"] != "val2" {
		t.Errorf("unexpected settings: %v", settings)
	}
}

func TestSettingsIsolation(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "iso_s1@test.com", "pass", false)
	u2 := seedUser(t, store, "iso_s2@test.com", "pass", false)

	if err := store.SetSetting(ctx, "secret", "u1only", u1.ID); err != nil {
		t.Fatalf("SetSetting secret: %v", err)
	}

	val, _ := store.GetSetting(ctx, "secret", u2.ID)
	if val != "" {
		t.Errorf("user2 should not see user1's settings, got %q", val)
	}
}

func TestSetSettingOverwrite(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "ow@test.com", "pass", false)

	if err := store.SetSetting(ctx, "k", "old", u.ID); err != nil {
		t.Fatalf("SetSetting old: %v", err)
	}
	if err := store.SetSetting(ctx, "k", "new", u.ID); err != nil {
		t.Fatalf("SetSetting new: %v", err)
	}

	val, _ := store.GetSetting(ctx, "k", u.ID)
	if val != "new" {
		t.Errorf("expected overwritten value 'new', got %q", val)
	}
}

func TestIsRegistrationOpen_Default(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	open, err := store.IsRegistrationOpen(ctx)
	if err != nil {
		t.Fatalf("IsRegistrationOpen: %v", err)
	}
	if !open {
		t.Error("registration should be open by default")
	}
}

func TestSetRegistrationOpen(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	if err := store.SetRegistrationOpen(ctx, false); err != nil {
		t.Fatalf("SetRegistrationOpen(false): %v", err)
	}
	open, _ := store.IsRegistrationOpen(ctx)
	if open {
		t.Error("registration should be closed after SetRegistrationOpen(false)")
	}

	if err := store.SetRegistrationOpen(ctx, true); err != nil {
		t.Fatalf("SetRegistrationOpen(true): %v", err)
	}
	open, _ = store.IsRegistrationOpen(ctx)
	if !open {
		t.Error("registration should be open after SetRegistrationOpen(true)")
	}
}

func TestAppSettingsVsUserSettings(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "mix@test.com", "pass", false)

	// Set a user setting with the same key as the app setting
	if err := store.SetSetting(ctx, "registration_open", "user_value", u.ID); err != nil {
		t.Fatalf("SetSetting registration_open: %v", err)
	}
	if err := store.SetRegistrationOpen(ctx, false); err != nil {
		t.Fatalf("SetRegistrationOpen: %v", err)
	}

	// App setting should be independent
	open, _ := store.IsRegistrationOpen(ctx)
	if open {
		t.Error("app registration should be closed")
	}

	val, _ := store.GetSetting(ctx, "registration_open", u.ID)
	if val != "user_value" {
		t.Errorf("user setting 'registration_open' = %q, want user_value", val)
	}
}
