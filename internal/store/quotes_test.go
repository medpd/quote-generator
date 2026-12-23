package store

import (
	"context"
	"errors"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
)

func TestCreateQuoteTx(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "q@test.com", "pass", false)

	id, err := store.CreateQuoteTx(ctx, QuoteSaveInput{
		UserID:      u.ID,
		Name:        "Test Quote",
		Client:      model.ClientSnapshot{CompanyName: "ClientCo"},
		QuoteNumber: "QN-001",
		VATRate:     model.DefaultVATRate,
		TotalValue:  100.0,
		TotalVAT:    123.0,
		TotalMarkup: 20.0,
	})
	if err != nil {
		t.Fatalf("CreateQuoteTx: %v", err)
	}
	if id == 0 {
		t.Error("expected non-zero quote ID")
	}

	versions, err := store.GetQuoteVersions(ctx, int(id), u.ID)
	if err != nil {
		t.Fatalf("GetQuoteVersions: %v", err)
	}
	if len(versions) != 1 || versions[0].Version != 1 {
		t.Errorf("expected initial v1 version row, got %+v", versions)
	}
}

func TestGetAllQuotesScoped(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "qa@test.com", "pass", false)
	u2 := seedUser(t, store, "qb@test.com", "pass", false)

	if _, err := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u1.ID, Name: "Q1", Client: model.ClientSnapshot{CompanyName: "C1"}, VATRate: 23, TotalValue: 100, TotalVAT: 123, TotalMarkup: 20}); err != nil {
		t.Fatalf("CreateQuoteTx u1: %v", err)
	}
	if _, err := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u2.ID, Name: "Q2", Client: model.ClientSnapshot{CompanyName: "C2"}, VATRate: 23, TotalValue: 200, TotalVAT: 246, TotalMarkup: 40}); err != nil {
		t.Fatalf("CreateQuoteTx u2: %v", err)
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
	id, _ := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u.ID, Name: "My Quote", Client: model.ClientSnapshot{CompanyName: "Client"}, QuoteNumber: "QN-1", VATRate: 23, TotalValue: 500, TotalVAT: 615, TotalMarkup: 100})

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

func TestCreateQuoteTx_WithItems(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "tx@test.com", "pass", false)
	items := []model.DBRecord{
		{Name: "A", Value: "10", Quantity: 1, Markup: "0"},
		{Name: "B", Value: "20", Quantity: 2, Markup: "5"},
	}

	qid, err := store.CreateQuoteTx(ctx, QuoteSaveInput{
		UserID:      u.ID,
		Name:        "Tx Quote",
		Client:      model.ClientSnapshot{CompanyName: "Client"},
		QuoteNumber: "QN-TX",
		VATRate:     0,
		TotalValue:  50,
		TotalVAT:    50,
		TotalMarkup: 5,
		Items:       items,
	})
	if err != nil {
		t.Fatalf("CreateQuoteTx: %v", err)
	}

	q, err := store.GetQuote(ctx, int(qid), u.ID)
	if err != nil {
		t.Fatalf("GetQuote: %v", err)
	}
	if q.VATRate != 0 {
		t.Errorf("explicit 0%% VATRate = %v, want 0", q.VATRate)
	}

	gotItems, _ := store.GetQuoteItems(ctx, int(qid), u.ID)
	if len(gotItems) != 2 {
		t.Errorf("expected 2 items, got %d", len(gotItems))
	}
}

func TestGetAllQuotesAdmin(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "adm1@test.com", "pass", false)
	u2 := seedUser(t, store, "adm2@test.com", "pass", false)

	if _, err := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u1.ID, Name: "Q1", VATRate: 23, TotalValue: 100, TotalVAT: 123}); err != nil {
		t.Fatalf("CreateQuoteTx u1: %v", err)
	}
	if _, err := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u2.ID, Name: "Q2", VATRate: 23, TotalValue: 200, TotalVAT: 246}); err != nil {
		t.Fatalf("CreateQuoteTx u2: %v", err)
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

	if _, err := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u.ID, Name: "Q1", Client: model.ClientSnapshot{CompanyName: "C1"}, QuoteNumber: "20261201-1-000001", VATRate: 23, TotalValue: 100, TotalVAT: 123}); err != nil {
		t.Fatalf("first CreateQuoteTx: %v", err)
	}

	_, err := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u.ID, Name: "Q2", Client: model.ClientSnapshot{CompanyName: "C2"}, QuoteNumber: "20261201-1-000001", VATRate: 23, TotalValue: 200, TotalVAT: 246})
	if err == nil {
		t.Fatal("expected unique constraint error for duplicate quote_number")
	}
	if !IsUniqueConstraintErr(err) {
		t.Errorf("expected IsUniqueConstraintErr=true, got err: %v", err)
	}

	// Empty quote numbers remain permitted for legacy records.
	if _, err := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u.ID, Name: "Legacy1", Client: model.ClientSnapshot{CompanyName: "C1"}, QuoteNumber: "", VATRate: 23, TotalValue: 10, TotalVAT: 12.3}); err != nil {
		t.Fatalf("legacy empty quote_number 1 failed: %v", err)
	}
	if _, err := store.CreateQuoteTx(ctx, QuoteSaveInput{UserID: u.ID, Name: "Legacy2", Client: model.ClientSnapshot{CompanyName: "C2"}, QuoteNumber: "", VATRate: 23, TotalValue: 20, TotalVAT: 24.6}); err != nil {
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

	v1Items := []model.DBRecord{{Name: "Old Item", Value: "100.00", Quantity: 1, Markup: "0.00"}}
	qid := int(seedQuote(t, store, u.ID, "Versioned Quote", v1Items))
	origQuote, _ := store.GetQuote(ctx, qid, u.ID)

	// Save v2 under the same ID
	v2Items := []model.DBRecord{
		{Name: "New Item A", Value: "150.00", Quantity: 2, Markup: "10.00"},
		{Name: "New Item B", Value: "50.00", Quantity: 1, Markup: "0.00"},
	}
	newVer, err := store.SaveNewQuoteVersionTx(ctx, qid, QuoteSaveInput{
		UserID:      u.ID,
		Name:        "Versioned Quote",
		Client:      model.ClientSnapshot{CompanyName: "Client V2"},
		VATRate:     model.DefaultVATRate,
		TotalValue:  380.0,
		TotalVAT:    467.4,
		TotalMarkup: 30.0,
		Items:       v2Items,
	})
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

	// History should contain both v2 and v1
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

func TestQuoteItemDescriptionAndLinkLifecycle(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "dl@test.com", "pass", false)
	if _, err := store.Create(ctx, u.ID, "Serwer", "1000.00", 1, "10.00", "wew", "36 mies.", "Opis v1\nLinia 2", "https://x-kom.pl/p/1"); err != nil {
		t.Fatalf("Create draft: %v", err)
	}
	draftItems, err := store.GetAll(ctx, u.ID)
	if err != nil || len(draftItems) != 1 {
		t.Fatalf("GetAll draft: len=%d err=%v", len(draftItems), err)
	}

	qid, err := store.SaveQuoteFromDraftTx(ctx, QuoteSaveInput{
		UserID:      u.ID,
		Name:        "Oferta Opis Link",
		QuoteNumber: "QN-DL-1",
		Client:      model.ClientSnapshot{CompanyName: "Klient"},
		VATRate:     23,
		TotalValue:  1100,
		TotalVAT:    1353,
		TotalMarkup: 100,
		Items:       draftItems,
	})
	if err != nil {
		t.Fatalf("SaveQuoteFromDraftTx: %v", err)
	}

	items, err := store.GetQuoteItems(ctx, int(qid), u.ID)
	if err != nil || len(items) != 1 || items[0].Description != "Opis v1\nLinia 2" || items[0].Link != "https://x-kom.pl/p/1" {
		t.Fatalf("GetQuoteItems mismatch: %+v err=%v", items, err)
	}

	if _, err := store.LoadQuoteToDraftTx(ctx, int(qid), u.ID); err != nil {
		t.Fatalf("LoadQuoteToDraftTx: %v", err)
	}
	loaded, err := store.GetAll(ctx, u.ID)
	if err != nil || len(loaded) != 1 || loaded[0].Description != "Opis v1\nLinia 2" || loaded[0].Link != "https://x-kom.pl/p/1" {
		t.Fatalf("loaded draft mismatch: %+v err=%v", loaded, err)
	}

	loaded[0].Description = "Opis v2"
	loaded[0].Link = "https://morele.net/p/2"
	if ver, err := store.SaveNewQuoteVersionTx(ctx, int(qid), QuoteSaveInput{
		UserID:      u.ID,
		Name:        "Oferta Opis Link",
		Client:      model.ClientSnapshot{CompanyName: "Klient"},
		VATRate:     23,
		TotalValue:  1100,
		TotalVAT:    1353,
		TotalMarkup: 100,
		Items:       loaded,
	}); err != nil || ver != 2 {
		t.Fatalf("SaveNewQuoteVersionTx: ver=%d err=%v", ver, err)
	}

	_, v1Items, err := store.GetQuoteVersionItems(ctx, int(qid), 1, u.ID)
	if err != nil || v1Items[0].Description != "Opis v1\nLinia 2" || v1Items[0].Link != "https://x-kom.pl/p/1" {
		t.Errorf("v1 snapshot mismatch: %+v err=%v", v1Items, err)
	}
	_, v2Items, err := store.GetQuoteVersionItems(ctx, int(qid), 2, u.ID)
	if err != nil || v2Items[0].Description != "Opis v2" || v2Items[0].Link != "https://morele.net/p/2" {
		t.Errorf("v2 snapshot mismatch: %+v err=%v", v2Items, err)
	}

	copyID, err := store.CopyQuote(ctx, int(qid), u.ID)
	if err != nil {
		t.Fatalf("CopyQuote: %v", err)
	}
	copied, err := store.GetQuoteItems(ctx, int(copyID), u.ID)
	if err != nil || len(copied) != 1 || copied[0].Description != "Opis v2" || copied[0].Link != "https://morele.net/p/2" {
		t.Errorf("copied quote items mismatch: %+v err=%v", copied, err)
	}

	byUser, err := store.GetAllQuoteItemsByUser(ctx, u.ID)
	if err != nil || len(byUser[int(copyID)]) != 1 || byUser[int(copyID)][0].Link != "https://morele.net/p/2" {
		t.Errorf("GetAllQuoteItemsByUser mismatch: %+v err=%v", byUser[int(copyID)], err)
	}
}

func TestTransferQuote_Success(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	owner := seedUser(t, store, "owner@test.com", "pass", false)
	target := seedUser(t, store, "target@test.com", "pass", false)
	third := seedUser(t, store, "third@test.com", "pass", false)

	clientID, err := store.CreateClient(ctx, owner.ID, model.Client{
		CompanyName: "Acme Corp",
		VatID:       "PL1234567890",
		Email:       "billing@acme.test",
	})
	if err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	cid := int(clientID)

	qid64, err := store.CreateQuoteTx(ctx, QuoteSaveInput{
		UserID:      owner.ID,
		Name:        "Transferable Quote",
		QuoteNumber: "QN-TR-001",
		Client: model.ClientSnapshot{
			ClientID:    &cid,
			CompanyName: "Acme Corp",
			VatID:       "PL1234567890",
			Email:       "billing@acme.test",
		},
		VATRate:     23,
		TotalValue:  1000,
		TotalVAT:    1230,
		TotalMarkup: 100,
		Items: []model.DBRecord{
			{Name: "Server", Value: "1000", Quantity: 1, Markup: "10"},
		},
	})
	if err != nil {
		t.Fatalf("CreateQuoteTx: %v", err)
	}
	qid := int(qid64)

	// Share with both target and third party, and load into drafts of owner & third party.
	if _, err := store.ShareQuote(ctx, qid, owner.ID, target.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote target: %v", err)
	}
	if _, err := store.ShareQuote(ctx, qid, owner.ID, third.ID, model.SharePermissionEdit); err != nil {
		t.Fatalf("ShareQuote third: %v", err)
	}
	if _, err := store.LoadQuoteToDraftTx(ctx, qid, owner.ID); err != nil {
		t.Fatalf("LoadQuoteToDraftTx owner: %v", err)
	}
	if _, err := store.LoadQuoteToDraftTx(ctx, qid, third.ID); err != nil {
		t.Fatalf("LoadQuoteToDraftTx third: %v", err)
	}

	// Transfer keeping third-party shares (clearShares = false).
	if err := store.TransferQuote(ctx, qid, target.ID, false); err != nil {
		t.Fatalf("TransferQuote(clearShares=false): %v", err)
	}

	got, err := store.GetOwnedQuote(ctx, qid, target.ID)
	if err != nil {
		t.Fatalf("GetOwnedQuote target: %v", err)
	}
	if got.UserID != target.ID {
		t.Errorf("UserID = %d, want %d", got.UserID, target.ID)
	}
	if got.QuoteNumber != "QN-TR-001" {
		t.Errorf("QuoteNumber = %q, want QN-TR-001", got.QuoteNumber)
	}
	if got.ClientID != nil {
		t.Errorf("ClientID = %v, want nil after cross-user transfer", got.ClientID)
	}
	if got.ClientCompanyName != "Acme Corp" || got.ClientVatID != "PL1234567890" {
		t.Errorf("client snapshot lost: %+v", got.ClientSnapshot())
	}

	// Version snapshot client_id should also be cleared.
	versions, err := store.GetQuoteVersions(ctx, qid, target.ID)
	if err != nil || len(versions) != 1 {
		t.Fatalf("GetQuoteVersions: len=%d err=%v", len(versions), err)
	}
	if versions[0].ClientID != nil {
		t.Errorf("version ClientID = %v, want nil", versions[0].ClientID)
	}

	// Target must not appear in quote_shares, while third party remains shared.
	shares, err := store.GetQuoteShares(ctx, qid, target.ID)
	if err != nil {
		t.Fatalf("GetQuoteShares: %v", err)
	}
	if len(shares) != 1 || shares[0].SharedWithUserID != third.ID {
		t.Errorf("shares after transfer(clearShares=false) = %+v, want only third(%d)", shares, third.ID)
	}

	// Old owner's draft linkage should be cleared.
	ownerDraft, err := store.GetDraftMeta(ctx, owner.ID)
	if err != nil || ownerDraft == nil || ownerDraft.SourceQuoteID != 0 {
		t.Errorf("owner draft source_quote_id should be cleared, got %+v err=%v", ownerDraft, err)
	}
	// Third party's draft linkage stays intact when clearShares=false.
	thirdDraft, err := store.GetDraftMeta(ctx, third.ID)
	if err != nil || thirdDraft == nil || thirdDraft.SourceQuoteID != qid {
		t.Errorf("third draft source_quote_id should remain %d, got %+v err=%v", qid, thirdDraft, err)
	}

	// Transfer again to owner with clearShares=true: all shares & third-party draft linkage cleared.
	if err := store.TransferQuote(ctx, qid, owner.ID, true); err != nil {
		t.Fatalf("TransferQuote(clearShares=true): %v", err)
	}
	sharesAfter, err := store.GetQuoteShares(ctx, qid, owner.ID)
	if err != nil || len(sharesAfter) != 0 {
		t.Errorf("expected 0 shares after clearShares=true, got %+v err=%v", sharesAfter, err)
	}
	thirdDraftAfter, err := store.GetDraftMeta(ctx, third.ID)
	if err != nil || thirdDraftAfter == nil || thirdDraftAfter.SourceQuoteID != 0 {
		t.Errorf("third draft source_quote_id should be cleared after clearShares=true, got %+v err=%v", thirdDraftAfter, err)
	}
}

func TestTransferQuote_Errors(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	owner := seedUser(t, store, "te_owner@test.com", "pass", false)
	qid := int(seedQuote(t, store, owner.ID, "My Quote", nil))

	if err := store.TransferQuote(ctx, qid, owner.ID, false); !errors.Is(err, ErrSameQuoteOwner) {
		t.Errorf("same owner err = %v, want ErrSameQuoteOwner", err)
	}
	if err := store.TransferQuote(ctx, 99999, owner.ID, false); !errors.Is(err, ErrQuoteNotFound) {
		t.Errorf("missing quote err = %v, want ErrQuoteNotFound", err)
	}
	if err := store.TransferQuote(ctx, qid, 99999, false); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("missing user err = %v, want ErrUserNotFound", err)
	}
}

func TestTransferQuotesTx_Bulk(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, store, "bulk1@test.com", "pass", false)
	u2 := seedUser(t, store, "bulk2@test.com", "pass", false)
	target := seedUser(t, store, "bulk_target@test.com", "pass", true)

	q1 := int(seedQuote(t, store, u1.ID, "Q1", nil))
	q2 := int(seedQuote(t, store, u2.ID, "Q2", nil))
	qOwned := int(seedQuote(t, store, target.ID, "QOwned", nil))

	// Atomicity check: nonexistent quote rolls back the entire transaction.
	if _, _, err := store.TransferQuotesTx(ctx, []int{q1, 99999}, target.ID, false); !errors.Is(err, ErrQuoteNotFound) {
		t.Fatalf("expected ErrQuoteNotFound on rollback test, got %v", err)
	}
	if _, err := store.GetOwnedQuote(ctx, q1, u1.ID); err != nil {
		t.Fatalf("q1 should remain owned by u1 after rolled-back bulk transfer: %v", err)
	}

	transferred, skipped, err := store.TransferQuotesTx(ctx, []int{q1, q2, qOwned, q1}, target.ID, false)
	if err != nil {
		t.Fatalf("TransferQuotesTx: %v", err)
	}
	if transferred != 2 || skipped != 1 {
		t.Errorf("transferred=%d skipped=%d, want 2 and 1", transferred, skipped)
	}

	for _, id := range []int{q1, q2, qOwned} {
		if _, err := store.GetOwnedQuote(ctx, id, target.ID); err != nil {
			t.Errorf("quote %d should now be owned by target: %v", id, err)
		}
	}
}

func TestCopyQuotesTx(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	src := seedUser(t, store, "cp_src@test.com", "pass", false)
	dst := seedUser(t, store, "cp_dst@test.com", "pass", false)

	cid64, err := store.CreateClient(ctx, src.ID, model.Client{CompanyName: "Snap Client"})
	if err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	cid := int(cid64)
	items := []model.DBRecord{{Name: "Widget", Value: "50", Quantity: 2, Markup: "10"}}

	q1, err := store.CreateQuoteTx(ctx, QuoteSaveInput{
		UserID:      src.ID,
		Name:        "Copy One",
		QuoteNumber: "QN-CP-1",
		Client:      model.ClientSnapshot{ClientID: &cid, CompanyName: "Snap Client"},
		VATRate:     23,
		TotalValue:  110,
		TotalVAT:    135.3,
		TotalMarkup: 10,
		Items:       items,
	})
	if err != nil {
		t.Fatalf("CreateQuoteTx q1: %v", err)
	}
	q2 := seedQuote(t, store, src.ID, "Copy Two", items)

	newIDs, err := store.CopyQuotesTx(ctx, []int{int(q1), int(q2), int(q1)}, dst.ID)
	if err != nil {
		t.Fatalf("CopyQuotesTx: %v", err)
	}
	if len(newIDs) != 2 {
		t.Fatalf("expected 2 copied quotes, got %d", len(newIDs))
	}

	copied1, err := store.GetOwnedQuote(ctx, int(newIDs[0]), dst.ID)
	if err != nil {
		t.Fatalf("GetOwnedQuote copied1: %v", err)
	}
	if copied1.ClientID != nil {
		t.Errorf("copied quote ClientID = %v, want nil across users", copied1.ClientID)
	}
	if copied1.ClientCompanyName != "Snap Client" {
		t.Errorf("copied quote ClientCompanyName = %q, want Snap Client", copied1.ClientCompanyName)
	}
	if copied1.QuoteNumber == "QN-CP-1" || copied1.QuoteNumber == "" {
		t.Errorf("copied quote should get a fresh quote number, got %q", copied1.QuoteNumber)
	}
	// Originals remain owned by src.
	if _, err := store.GetOwnedQuote(ctx, int(q1), src.ID); err != nil {
		t.Errorf("original q1 should still belong to src: %v", err)
	}
	copiedItems, err := store.GetQuoteItems(ctx, int(newIDs[0]), dst.ID)
	if err != nil || len(copiedItems) != 1 || copiedItems[0].Name != "Widget" {
		t.Errorf("copied items mismatch: %+v err=%v", copiedItems, err)
	}
}

func TestAdminDeleteQuote(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, store, "ad_del@test.com", "pass", false)
	qid := int(seedQuote(t, store, u.ID, "To Delete", nil))
	if _, err := store.LoadQuoteToDraftTx(ctx, qid, u.ID); err != nil {
		t.Fatalf("LoadQuoteToDraftTx: %v", err)
	}

	if err := store.AdminDeleteQuote(ctx, qid); err != nil {
		t.Fatalf("AdminDeleteQuote: %v", err)
	}
	if _, err := store.GetQuote(ctx, qid, u.ID); err == nil {
		t.Error("expected quote to be deleted")
	}
	dm, err := store.GetDraftMeta(ctx, u.ID)
	if err != nil || dm == nil || dm.SourceQuoteID != 0 {
		t.Errorf("draft_meta source_quote_id should be cleared, got %+v err=%v", dm, err)
	}
	if err := store.AdminDeleteQuote(ctx, qid); !errors.Is(err, ErrQuoteNotFound) {
		t.Errorf("second AdminDeleteQuote err = %v, want ErrQuoteNotFound", err)
	}
}

func TestGetAdminQuotesAndStats(t *testing.T) {
	store := newTestDB(t)
	ctx := context.Background()

	admin := seedUser(t, store, "stats_adm@test.com", "pass", true)
	member := seedUser(t, store, "stats_mem@test.com", "pass", false)
	if _, err := store.CreateClient(ctx, member.ID, model.Client{CompanyName: "Client A"}); err != nil {
		t.Fatalf("CreateClient: %v", err)
	}

	qWonID, err := store.CreateQuoteTx(ctx, QuoteSaveInput{
		UserID:      member.ID,
		Name:        "Won Quote",
		VATRate:     23,
		TotalValue:  1000,
		TotalVAT:    1230,
		TotalMarkup: 100,
		Items:       []model.DBRecord{{Name: "Item A", Value: "500", Quantity: 2, Markup: "0"}, {Name: "Item B", Value: "100", Quantity: 1, Markup: "0"}},
	})
	if err != nil {
		t.Fatalf("CreateQuoteTx won: %v", err)
	}
	if err := store.UpdateQuoteStatus(ctx, int(qWonID), member.ID, model.QuoteStatusWon); err != nil {
		t.Fatalf("UpdateQuoteStatus won: %v", err)
	}
	qActID := int(seedQuote(t, store, admin.ID, "Active Quote", nil))
	if _, err := store.ShareQuote(ctx, int(qWonID), member.ID, admin.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote: %v", err)
	}

	quotes, err := store.GetAdminQuotes(ctx)
	if err != nil {
		t.Fatalf("GetAdminQuotes: %v", err)
	}
	if len(quotes) != 2 {
		t.Fatalf("expected 2 quotes, got %d", len(quotes))
	}
	var foundWon bool
	for _, aq := range quotes {
		if aq.ID == int(qWonID) {
			foundWon = true
			if aq.OwnerEmail != "stats_mem@test.com" || aq.OwnerIsAdmin {
				t.Errorf("unexpected owner metadata: %+v", aq)
			}
			if aq.ItemCount != 2 || aq.ShareCount != 1 {
				t.Errorf("ItemCount=%d ShareCount=%d, want 2 and 1", aq.ItemCount, aq.ShareCount)
			}
		}
		if aq.ID == qActID && (!aq.OwnerIsAdmin || aq.OwnerEmail != "stats_adm@test.com") {
			t.Errorf("unexpected admin quote metadata: %+v", aq)
		}
	}
	if !foundWon {
		t.Error("won quote missing from GetAdminQuotes")
	}

	stats, err := store.GetAdminStats(ctx)
	if err != nil {
		t.Fatalf("GetAdminStats: %v", err)
	}
	if stats.TotalUsers != 2 || stats.AdminUsers != 1 {
		t.Errorf("user stats mismatch: %+v", stats)
	}
	if stats.TotalQuotes != 2 || stats.WonQuotes != 1 || stats.ActiveQuotes != 1 || stats.ArchivedQuotes != 0 {
		t.Errorf("quote stats mismatch: %+v", stats)
	}
	if stats.WonRevenueNet != 1000 || stats.WonRevenueGross != 1230 {
		t.Errorf("won revenue mismatch: net=%v gross=%v", stats.WonRevenueNet, stats.WonRevenueGross)
	}
	if stats.TotalShares != 1 || stats.TotalClients != 1 {
		t.Errorf("shares/clients mismatch: %+v", stats)
	}
}
