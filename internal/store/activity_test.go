package store

import (
	"context"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
)

func TestLogActivity(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "act@test.com", "pass", false)

	if err := store.LogActivity(ctx, u.ID, model.ActionAdd, "test item"); err != nil {
		t.Fatalf("LogActivity: %v", err)
	}

	entries, err := store.GetRecentActivity(ctx, u.ID, 10)
	if err != nil {
		t.Fatalf("GetRecentActivity: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Action != model.ActionAdd {
		t.Errorf("Action = %q, want %q", entries[0].Action, model.ActionAdd)
	}
	if entries[0].Detail != "test item" {
		t.Errorf("Detail = %q, want test item", entries[0].Detail)
	}
}

func TestGetRecentActivity_Limit(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "lim@test.com", "pass", false)

	for i := 0; i < 5; i++ {
		if err := store.LogActivity(ctx, u.ID, model.ActionAdd, ""); err != nil {
			t.Fatalf("LogActivity: %v", err)
		}
	}

	entries, _ := store.GetRecentActivity(ctx, u.ID, 3)
	if len(entries) != 3 {
		t.Errorf("expected 3 entries with limit=3, got %d", len(entries))
	}

	entries2, _ := store.GetRecentActivity(ctx, u.ID, 10)
	if len(entries2) != 5 {
		t.Errorf("expected 5 entries with limit=10, got %d", len(entries2))
	}
}

func TestLogActivityPrune(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "prune@test.com", "pass", false)

	for i := 0; i < 205; i++ {
		if err := store.LogActivity(ctx, u.ID, model.ActionAdd, ""); err != nil {
			t.Fatalf("LogActivity iteration %d: %v", i, err)
		}
	}

	entries, _ := store.GetRecentActivity(ctx, u.ID, 300)
	if len(entries) != 200 {
		t.Errorf("expected 200 entries after prune, got %d", len(entries))
	}
}

func TestLogActivityScoped(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "act1@test.com", "pass", false)
	u2 := seedUser(t, store, "act2@test.com", "pass", false)

	if err := store.LogActivity(ctx, u1.ID, model.ActionAdd, "u1 item"); err != nil {
		t.Fatalf("LogActivity u1: %v", err)
	}
	if err := store.LogActivity(ctx, u2.ID, model.ActionEdit, "u2 item"); err != nil {
		t.Fatalf("LogActivity u2: %v", err)
	}

	e1, _ := store.GetRecentActivity(ctx, u1.ID, 10)
	e2, _ := store.GetRecentActivity(ctx, u2.ID, 10)

	if len(e1) != 1 || e1[0].Detail != "u1 item" {
		t.Errorf("u1 activity: expected [u1 item], got %v", e1)
	}
	if len(e2) != 1 || e2[0].Detail != "u2 item" {
		t.Errorf("u2 activity: expected [u2 item], got %v", e2)
	}
}

func TestGetRecentActivity_OldestFirst(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "ord@test.com", "pass", false)

	if err := store.LogActivity(ctx, u.ID, model.ActionAdd, "first"); err != nil {
		t.Fatalf("LogActivity first: %v", err)
	}
	if err := store.LogActivity(ctx, u.ID, model.ActionEdit, "second"); err != nil {
		t.Fatalf("LogActivity second: %v", err)
	}
	if err := store.LogActivity(ctx, u.ID, model.ActionDelete, "third"); err != nil {
		t.Fatalf("LogActivity third: %v", err)
	}

	entries, _ := store.GetRecentActivity(ctx, u.ID, 10)
	if len(entries) != 3 {
		t.Fatalf("expected 3, got %d", len(entries))
	}
	// Ordered by id DESC, so most recent first
	if entries[0].Detail != "third" {
		t.Errorf("first entry (most recent) = %q, want third", entries[0].Detail)
	}
	if entries[2].Detail != "first" {
		t.Errorf("last entry (oldest) = %q, want first", entries[2].Detail)
	}
}
