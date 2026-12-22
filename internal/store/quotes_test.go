package store

import (
	"context"
	"errors"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
)

func TestCreateQuote(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "q@test.com", "pass", false)

	id, err := store.CreateQuote(ctx, u.ID, "Test Quote", "ClientCo", "QN-001", 100.0, 123.0, 20.0)
	if err != nil {
		t.Fatalf("CreateQuote: %v", err)
	}
	if id == 0 {
		t.Error("expected non-zero quote ID")
	}
}

func TestGetAllQuotesScoped(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "qa@test.com", "pass", false)
	u2 := seedUser(t, store, "qb@test.com", "pass", false)

	if _, err := store.CreateQuote(ctx, u1.ID, "Q1", "C1", "", 100, 123, 20); err != nil {
		t.Fatalf("CreateQuote u1: %v", err)
	}
	if _, err := store.CreateQuote(ctx, u2.ID, "Q2", "C2", "", 200, 246, 40); err != nil {
		t.Fatalf("CreateQuote u2: %v", err)
	}

	q1, _ := store.GetAllQuotes(ctx, u1.ID)
	q2, _ := store.GetAllQuotes(ctx, u2.ID)

	if len(q1) != 1 || q1[0].Name != "Q1" {
		t.Errorf("u1 quotes: expected [Q1], got %v", q1)
	}
	if len(q2) != 1 || q2[0].Name != "Q2" {
		t.Errorf("u2 quotes: expected [Q2], got %v", q2)
	}
}

func TestGetQuote(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "gq@test.com", "pass", false)
	id, _ := store.CreateQuote(ctx, u.ID, "My Quote", "Client", "QN-1", 500, 615, 100)

	q, err := store.GetQuote(ctx, int(id), u.ID)
	if err != nil {
		t.Fatalf("GetQuote: %v", err)
	}
	if q.Name != "My Quote" {
		t.Errorf("Name = %q, want My Quote", q.Name)
	}
	if q.TotalValue != 500 {
		t.Errorf("TotalValue = %f, want 500", q.TotalValue)
	}
}

func TestGetQuote_NotFound(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "gq2@test.com", "pass", false)
	_, err := store.GetQuote(ctx, 9999, u.ID)
	if err == nil {
		t.Error("expected error for nonexistent quote")
	}
}

func TestGetQuoteItems(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "qi@test.com", "pass", false)
	items := []model.DBRecord{
		{Name: "Item1", Value: "100", Quantity: 2, Markup: "10"},
		{Name: "Item2", Value: "50", Quantity: 1, Markup: "0"},
	}
	qid := seedQuote(t, store, u.ID, "Quote with Items", items)

	got, err := store.GetQuoteItems(ctx, int(qid), u.ID)
	if err != nil {
		t.Fatalf("GetQuoteItems: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 items, got %d", len(got))
	}
	if got[0].Name != "Item1" {
		t.Errorf("item[0].Name = %q, want Item1", got[0].Name)
	}
}

func TestGetQuoteItems_AccessDenied(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "qi1@test.com", "pass", false)
	u2 := seedUser(t, store, "qi2@test.com", "pass", false)

	items := []model.DBRecord{{Name: "X", Value: "10", Quantity: 1, Markup: "0"}}
	qid := seedQuote(t, store, u1.ID, "Private Quote", items)

	_, err := store.GetQuoteItems(ctx, int(qid), u2.ID)
	if err == nil {
		t.Error("expected error when accessing another user's quote items")
	}
}

func TestDeleteQuote(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "dq@test.com", "pass", false)
	qid := seedQuote(t, store, u.ID, "Delete Me", nil)

	if err := store.DeleteQuote(ctx, int(qid), u.ID); err != nil {
		t.Fatalf("DeleteQuote: %v", err)
	}

	_, err := store.GetQuote(ctx, int(qid), u.ID)
	if err == nil {
		t.Error("expected error for deleted quote")
	}
}

func TestCopyQuote(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "cp@test.com", "pass", false)
	items := []model.DBRecord{
		{Name: "CopiedItem", Value: "200", Quantity: 3, Markup: "15", Comments: "test", Gwarancja: "1 rok"},
	}
	qid := seedQuote(t, store, u.ID, "Original Quote", items)

	newID, err := store.CopyQuote(ctx, int(qid), u.ID)
	if err != nil {
		t.Fatalf("CopyQuote: %v", err)
	}
	if newID == int64(qid) {
		t.Error("new quote ID should differ from original")
	}

	newQuote, _ := store.GetQuote(ctx, int(newID), u.ID)
	if newQuote.Name != "Original Quote" {
		t.Errorf("copied quote Name = %q, want Original Quote", newQuote.Name)
	}
	if newQuote.QuoteNumber == "" {
		t.Error("copied quote should have a generated QuoteNumber")
	}

	newItems, _ := store.GetQuoteItems(ctx, int(newID), u.ID)
	if len(newItems) != 1 {
		t.Fatalf("copied quote items: expected 1, got %d", len(newItems))
	}
	if newItems[0].Name != "CopiedItem" || newItems[0].Value != "200" || newItems[0].Quantity != 3 {
		t.Errorf("copied item mismatch: %+v", newItems[0])
	}
	if newItems[0].ID == items[0].ID {
		t.Error("copied item ID should differ from original")
	}
}

func TestCreateQuoteWithItemsTx(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "tx@test.com", "pass", false)
	items := []model.DBRecord{
		{Name: "A", Value: "10", Quantity: 1, Markup: "0"},
		{Name: "B", Value: "20", Quantity: 2, Markup: "5"},
	}

	qid, err := store.CreateQuoteWithItemsTx(ctx, u.ID, "Tx Quote", "Client", "QN-TX", 50, 61.5, 5, items)
	if err != nil {
		t.Fatalf("CreateQuoteWithItemsTx: %v", err)
	}

	gotItems, _ := store.GetQuoteItems(ctx, int(qid), u.ID)
	if len(gotItems) != 2 {
		t.Errorf("expected 2 items, got %d", len(gotItems))
	}
}

func TestSaveQuoteItem(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "sqi@test.com", "pass", false)
	qid, _ := store.CreateQuote(ctx, u.ID, "Solo Quote", "C", "", 0, 0, 0)

	item := model.DBRecord{Name: "Solo", Value: "300", Quantity: 1, Markup: "0", Comments: "", Gwarancja: ""}
	if err := store.SaveQuoteItem(ctx, qid, item); err != nil {
		t.Fatalf("SaveQuoteItem: %v", err)
	}

	items, _ := store.GetQuoteItems(ctx, int(qid), u.ID)
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Name != "Solo" {
		t.Errorf("Name = %q, want Solo", items[0].Name)
	}
}

func TestGetAllQuotesAdmin(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "adm1@test.com", "pass", false)
	u2 := seedUser(t, store, "adm2@test.com", "pass", false)

	if _, err := store.CreateQuote(ctx, u1.ID, "Q1", "", "", 100, 123, 0); err != nil {
		t.Fatalf("CreateQuote u1: %v", err)
	}
	if _, err := store.CreateQuote(ctx, u2.ID, "Q2", "", "", 200, 246, 0); err != nil {
		t.Fatalf("CreateQuote u2: %v", err)
	}

	all, err := store.GetAllQuotesAdmin(ctx)
	if err != nil {
		t.Fatalf("GetAllQuotesAdmin: %v", err)
	}
	if len(all) < 2 {
		t.Errorf("expected >=2 quotes from admin view, got %d", len(all))
	}
}

func TestQuoteNumberUniqueIndex(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "uniq@test.com", "pass", false)

	if _, err := store.CreateQuote(ctx, u.ID, "Q1", "C1", "20261201-1-000001", 100, 123, 0); err != nil {
		t.Fatalf("first CreateQuote: %v", err)
	}

	_, err := store.CreateQuote(ctx, u.ID, "Q2", "C2", "20261201-1-000001", 200, 246, 0)
	if err == nil {
		t.Fatal("expected unique constraint error for duplicate quote_number")
	}
	if !IsUniqueConstraintErr(err) {
		t.Errorf("expected IsUniqueConstraintErr=true, got err: %v", err)
	}

	// Empty quote numbers remain permitted for legacy records.
	if _, err := store.CreateQuote(ctx, u.ID, "Legacy1", "C1", "", 10, 12.3, 0); err != nil {
		t.Fatalf("legacy empty quote_number 1 failed: %v", err)
	}
	if _, err := store.CreateQuote(ctx, u.ID, "Legacy2", "C2", "", 20, 24.6, 0); err != nil {
		t.Fatalf("legacy empty quote_number 2 failed: %v", err)
	}
}

func TestUpdateQuoteStatus(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "st1@test.com", "pass", false)
	u2 := seedUser(t, store, "st2@test.com", "pass", false)

	qid := int(seedQuote(t, store, u1.ID, "Status Quote", nil))

	q, err := store.GetQuote(ctx, qid, u1.ID)
	if err != nil {
		t.Fatalf("GetQuote: %v", err)
	}
	if q.Status != model.QuoteStatusActive {
		t.Errorf("default status = %q, want %q", q.Status, model.QuoteStatusActive)
	}

	for _, next := range []string{model.QuoteStatusWon, model.QuoteStatusArchived, model.QuoteStatusActive} {
		if err := store.UpdateQuoteStatus(ctx, qid, u1.ID, next); err != nil {
			t.Fatalf("UpdateQuoteStatus(%q): %v", next, err)
		}
		q, err = store.GetQuote(ctx, qid, u1.ID)
		if err != nil {
			t.Fatalf("GetQuote after update: %v", err)
		}
		if q.Status != next {
			t.Errorf("status = %q, want %q", q.Status, next)
		}
	}

	if err := store.UpdateQuoteStatus(ctx, qid, u1.ID, "invalid_status"); err == nil {
		t.Error("expected error for invalid status")
	}

	if err := store.UpdateQuoteStatus(ctx, qid, u2.ID, model.QuoteStatusWon); err == nil {
		t.Error("expected error when another user attempts to change quote status")
	}
}

func TestLoadQuoteToDraftTx_BlockedWhenArchived(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "arch_load@test.com", "pass", false)
	seedRecord(t, store, u.ID, "Existing Draft", "50", 1, "0")

	items := []model.DBRecord{{Name: "Archived Item", Value: "100", Quantity: 1, Markup: "0"}}
	qid := int(seedQuote(t, store, u.ID, "Archived Quote", items))

	if err := store.UpdateQuoteStatus(ctx, qid, u.ID, model.QuoteStatusArchived); err != nil {
		t.Fatalf("UpdateQuoteStatus: %v", err)
	}

	_, err := store.LoadQuoteToDraftTx(ctx, qid, u.ID)
	if !errors.Is(err, ErrQuoteArchived) {
		t.Fatalf("LoadQuoteToDraftTx error = %v, want ErrQuoteArchived", err)
	}

	// Existing draft must remain untouched
	draft, _ := store.GetAll(ctx, u.ID)
	if len(draft) != 1 || draft[0].Name != "Existing Draft" {
		t.Errorf("existing draft should remain untouched, got %+v", draft)
	}
}

func TestSaveNewQuoteVersionTx_PreservesIDAndHistory(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "ver@test.com", "pass", false)

	// Seed legacy v1 quote (without quote_versions row)
	v1Items := []model.DBRecord{{Name: "Old Item", Value: "100.00", Quantity: 1, Markup: "0.00"}}
	qid := int(seedQuote(t, store, u.ID, "Versioned Quote", v1Items))
	origQuote, _ := store.GetQuote(ctx, qid, u.ID)

	// Save v2 under the same ID
	v2Items := []model.DBRecord{
		{Name: "New Item A", Value: "150.00", Quantity: 2, Markup: "10.00"},
		{Name: "New Item B", Value: "50.00", Quantity: 1, Markup: "0.00"},
	}
	newVer, err := store.SaveNewQuoteVersionTx(ctx, qid, u.ID, "Versioned Quote", "Client V2", model.DefaultVATRate, 380.0, 467.4, 30.0, v2Items)
	if err != nil {
		t.Fatalf("SaveNewQuoteVersionTx: %v", err)
	}
	if newVer != 2 {
		t.Errorf("newVersion = %d, want 2", newVer)
	}

	// Same ID, same quote number, incremented version, single quote row
	allQuotes, _ := store.GetAllQuotes(ctx, u.ID)
	if len(allQuotes) != 1 {
		t.Fatalf("expected 1 quote, got %d", len(allQuotes))
	}
	if allQuotes[0].ID != qid || allQuotes[0].Version != 2 || allQuotes[0].QuoteNumber != origQuote.QuoteNumber {
		t.Errorf("unexpected updated quote: %+v", allQuotes[0])
	}

	// History should contain both v2 and backfilled v1
	versions, err := store.GetQuoteVersions(ctx, qid, u.ID)
	if err != nil {
		t.Fatalf("GetQuoteVersions: %v", err)
	}
	if len(versions) != 2 || versions[0].Version != 2 || versions[1].Version != 1 {
		t.Fatalf("unexpected versions: %+v", versions)
	}

	// Historical v1 items remain intact
	_, gotV1Items, err := store.GetQuoteVersionItems(ctx, qid, 1, u.ID)
	if err != nil || len(gotV1Items) != 1 || gotV1Items[0].Name != "Old Item" {
		t.Errorf("v1 items mismatch: items=%+v err=%v", gotV1Items, err)
	}
	_, gotV2Items, err := store.GetQuoteVersionItems(ctx, qid, 2, u.ID)
	if err != nil || len(gotV2Items) != 2 || gotV2Items[0].Name != "New Item A" {
		t.Errorf("v2 items mismatch: items=%+v err=%v", gotV2Items, err)
	}
}
