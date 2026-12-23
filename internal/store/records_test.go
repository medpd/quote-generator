package store

import (
	"context"
	"testing"
)

func TestCreateAndGetByID(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "rec@test.com", "pass", false)

	id, err := store.Create(ctx, u.ID, "Widget", "99.99", 3, "10.00", "some comments", "2 lata", "Opis dla klienta", "https://example.com/item")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	rec, err := store.GetByID(ctx, int(id), u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if rec.Name != "Widget" {
		t.Errorf("Name = %q, want Widget", rec.Name)
	}
	if rec.Value != "99.99" {
		t.Errorf("Value = %q, want 99.99", rec.Value)
	}
	if rec.Quantity != 3 {
		t.Errorf("Quantity = %d, want 3", rec.Quantity)
	}
	if rec.Markup != "10.00" {
		t.Errorf("Markup = %q, want 10.00", rec.Markup)
	}
	if rec.Comments != "some comments" {
		t.Errorf("Comments = %q, want some comments", rec.Comments)
	}
	if rec.Gwarancja != "2 lata" {
		t.Errorf("Gwarancja = %q, want 2 lata", rec.Gwarancja)
	}
	if rec.Description != "Opis dla klienta" {
		t.Errorf("Description = %q, want %q", rec.Description, "Opis dla klienta")
	}
	if rec.Link != "https://example.com/item" {
		t.Errorf("Link = %q, want %q", rec.Link, "https://example.com/item")
	}
}

func TestGetAllScopedByUser(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "all@test.com", "pass", false)

	seedRecord(t, store, u.ID, "A", "10", 1, "0")
	seedRecord(t, store, u.ID, "B", "20", 2, "0")

	records, err := store.GetAll(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if len(records) != 2 {
		t.Errorf("expected 2 records, got %d", len(records))
	}
}

func TestGetAllEmpty(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "empty@test.com", "pass", false)

	records, err := store.GetAll(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

func TestUpdate(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "upd@test.com", "pass", false)
	id := seedRecord(t, store, u.ID, "Old Name", "50", 1, "5")

	rows, err := store.Update(ctx, int(id), u.ID, "New Name", "75", 2, "10", "updated", "3 lata", "Nowy opis", "https://shop.example/p/2")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if rows != 1 {
		t.Errorf("expected 1 row affected, got %d", rows)
	}

	rec, _ := store.GetByID(ctx, int(id), u.ID)
	if rec.Name != "New Name" {
		t.Errorf("Name = %q, want New Name", rec.Name)
	}
	if rec.Value != "75" {
		t.Errorf("Value = %q, want 75", rec.Value)
	}
	if rec.Description != "Nowy opis" {
		t.Errorf("Description = %q, want Nowy opis", rec.Description)
	}
	if rec.Link != "https://shop.example/p/2" {
		t.Errorf("Link = %q, want https://shop.example/p/2", rec.Link)
	}
}

func TestUpdateNonexistent(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "upd2@test.com", "pass", false)

	rows, err := store.Update(ctx, 9999, u.ID, "X", "1", 1, "0", "", "", "", "")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if rows != 0 {
		t.Errorf("expected 0 rows for nonexistent record, got %d", rows)
	}
}

func TestDelete(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "del@test.com", "pass", false)
	id := seedRecord(t, store, u.ID, "Delete Me", "10", 1, "0")

	rows, err := store.Delete(ctx, int(id), u.ID)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if rows != 1 {
		t.Errorf("expected 1 row deleted, got %d", rows)
	}

	_, err = store.GetByID(ctx, int(id), u.ID)
	if err == nil {
		t.Error("expected error for deleted record")
	}
}

func TestDeleteAll(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "delall@test.com", "pass", false)

	seedRecord(t, store, u.ID, "A", "10", 1, "0")
	seedRecord(t, store, u.ID, "B", "20", 1, "0")
	seedRecord(t, store, u.ID, "C", "30", 1, "0")

	if err := store.DeleteAll(ctx, u.ID); err != nil {
		t.Fatalf("DeleteAll: %v", err)
	}

	records, _ := store.GetAll(ctx, u.ID)
	if len(records) != 0 {
		t.Errorf("expected 0 records after DeleteAll, got %d", len(records))
	}
}

func TestRecordsIsolation(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "iso1@test.com", "pass", false)
	u2 := seedUser(t, store, "iso2@test.com", "pass", false)

	id := seedRecord(t, store, u1.ID, "Private", "100", 1, "0")

	_, err := store.GetByID(ctx, int(id), u2.ID)
	if err == nil {
		t.Error("user2 should not access user1's record via GetByID")
	}

	rows, err := store.Delete(ctx, int(id), u2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Error("user2 should not delete user1's record")
	}

	// Verify record still exists for u1
	rec, err := store.GetByID(ctx, int(id), u1.ID)
	if err != nil {
		t.Error("record should still exist for u1 after u2's delete attempt")
	}
	if rec == nil {
		t.Error("rec should not be nil")
	}
}

func TestReorderRecords(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "ro1@test.com", "pass", false)
	u2 := seedUser(t, store, "ro2@test.com", "pass", false)

	id1 := int(seedRecord(t, store, u1.ID, "First", "10", 1, "0"))
	id2 := int(seedRecord(t, store, u1.ID, "Second", "20", 1, "0"))
	id3 := int(seedRecord(t, store, u1.ID, "Third", "30", 1, "0"))
	otherID := int(seedRecord(t, store, u2.ID, "Other", "40", 1, "0"))

	// Reorder to [id3, id1, id2]
	if err := store.Reorder(ctx, u1.ID, []int{id3, id1, id2}); err != nil {
		t.Fatalf("Reorder failed: %v", err)
	}

	records, err := store.GetAll(ctx, u1.ID)
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	wantNames := []string{"Third", "First", "Second"}
	if len(records) != len(wantNames) {
		t.Fatalf("got %d records, want %d", len(records), len(wantNames))
	}
	for i, want := range wantNames {
		if records[i].Name != want {
			t.Errorf("records[%d].Name = %q, want %q", i, records[i].Name, want)
		}
	}

	// Newly added record should appear at the end
	seedRecord(t, store, u1.ID, "Fourth", "50", 1, "0")
	records, _ = store.GetAll(ctx, u1.ID)
	if len(records) != 4 || records[3].Name != "Fourth" {
		t.Errorf("expected newly added record at the end, got %+v", records)
	}

	// Reject cross-user IDs, duplicates, and empty lists
	if err := store.Reorder(ctx, u1.ID, []int{id1, otherID}); err == nil {
		t.Error("expected error when reordering another user's record")
	}
	if err := store.Reorder(ctx, u1.ID, []int{id1, id1}); err == nil {
		t.Error("expected error for duplicate IDs")
	}
	if err := store.Reorder(ctx, u1.ID, nil); err == nil {
		t.Error("expected error for empty IDs")
	}
}
