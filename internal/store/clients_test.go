package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
)

func TestClientsCRUDAndSearchAndIsolation(t *testing.T) {
	s := newTestDB(t)
	ctx := context.Background()

	u1 := seedUser(t, s, "owner@test.com", "pass", false)
	u2 := seedUser(t, s, "other@test.com", "pass", false)

	if _, err := s.CreateClient(ctx, u1.ID, model.Client{CompanyName: "   "}); !errors.Is(err, ErrClientNameRequired) {
		t.Fatalf("expected ErrClientNameRequired, got %v", err)
	}

	cid1, err := s.CreateClient(ctx, u1.ID, model.Client{
		CompanyName: "Acme Sp. z o.o.",
		Address:     "ul. Główna 1\n00-001 Warszawa",
		VatID:       "PL5250001111",
		ContactName: "Jan Kowalski",
		Email:       "jan@acme.pl",
		Phone:       "+48 500 100 200",
		Notes:       "VIP",
	})
	if err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	if _, err := s.CreateClient(ctx, u1.ID, model.Client{
		CompanyName: "Beta Corp",
		VatID:       "PL9998887776",
	}); err != nil {
		t.Fatalf("CreateClient 2: %v", err)
	}

	// Cross-user isolation
	if _, err := s.GetClient(ctx, u2.ID, int(cid1)); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("other user GetClient err = %v, want sql.ErrNoRows", err)
	}
	if err := s.UpdateClient(ctx, u2.ID, model.Client{ID: int(cid1), CompanyName: "Hijack"}); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("other user UpdateClient err = %v, want sql.ErrNoRows", err)
	}
	if err := s.DeleteClient(ctx, u2.ID, int(cid1)); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("other user DeleteClient err = %v, want sql.ErrNoRows", err)
	}

	// Search by VAT ID, contact, and literal %
	byVat, err := s.ListClients(ctx, u1.ID, "525000")
	if err != nil || len(byVat) != 1 || byVat[0].ID != int(cid1) {
		t.Errorf("ListClients(525000) = %+v err=%v", byVat, err)
	}
	byWildcard, err := s.ListClients(ctx, u1.ID, "%")
	if err != nil || len(byWildcard) != 0 {
		t.Errorf("ListClients(%%) should escape LIKE wildcard, got %+v err=%v", byWildcard, err)
	}

	// Update client
	if err := s.UpdateClient(ctx, u1.ID, model.Client{
		ID:          int(cid1),
		CompanyName: "Acme Polska S.A.",
		Address:     "ul. Nowa 5",
		VatID:       "PL5250001111",
		ContactName: "Anna Nowak",
		Email:       "anna@acme.pl",
		Phone:       "+48 500 300 400",
		Notes:       "Updated note",
	}); err != nil {
		t.Fatalf("UpdateClient: %v", err)
	}
	updated, err := s.GetClient(ctx, u1.ID, int(cid1))
	if err != nil || updated.CompanyName != "Acme Polska S.A." || updated.Notes != "Updated note" {
		t.Errorf("unexpected updated client: %+v err=%v", updated, err)
	}
}

func TestQuoteClientSnapshotImmutabilityAndDeleteSetNull(t *testing.T) {
	s := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, s, "snap@test.com", "pass", false)
	cid, err := s.CreateClient(ctx, u.ID, model.Client{
		CompanyName: "Original Co",
		Address:     "ul. Stara 10",
		VatID:       "PL1112223334",
		ContactName: "Piotr",
		Email:       "piotr@orig.pl",
		Phone:       "123-456",
		Notes:       "SECRET NOTE",
	})
	if err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	client, err := s.GetClient(ctx, u.ID, int(cid))
	if err != nil {
		t.Fatalf("GetClient: %v", err)
	}

	qid, err := s.CreateQuoteTx(ctx, QuoteSaveInput{
		UserID:      u.ID,
		Name:        "Snapshot Quote",
		Client:      client.Snapshot(),
		QuoteNumber: "QN-SNAP-1",
		VATRate:     23,
		TotalValue:  100,
		TotalVAT:    123,
		Items:       []model.DBRecord{{Name: "Item", Value: "100.00", Quantity: 1, Markup: "0.00"}},
	})
	if err != nil {
		t.Fatalf("CreateQuoteTx: %v", err)
	}

	// Verify QuoteCount includes the linked quote.
	listed, err := s.ListClients(ctx, u.ID, "")
	if err != nil || len(listed) != 1 || listed[0].QuoteCount != 1 {
		t.Fatalf("expected QuoteCount=1, got %+v err=%v", listed, err)
	}

	// Set draft client so we can also verify ON DELETE SET NULL on draft_meta.
	if err := s.SetDraftClient(ctx, u.ID, client.Snapshot()); err != nil {
		t.Fatalf("SetDraftClient: %v", err)
	}

	// Edit the client profile — historical quote and version snapshot MUST remain unchanged.
	if err := s.UpdateClient(ctx, u.ID, model.Client{
		ID:          int(cid),
		CompanyName: "Renamed Co",
		Address:     "ul. Nowa 99",
		VatID:       "PL9999999999",
		ContactName: "Someone Else",
		Email:       "new@renamed.pl",
		Phone:       "999-999",
	}); err != nil {
		t.Fatalf("UpdateClient: %v", err)
	}

	q, err := s.GetQuote(ctx, int(qid), u.ID)
	if err != nil {
		t.Fatalf("GetQuote after client edit: %v", err)
	}
	if q.ClientID == nil || *q.ClientID != int(cid) {
		t.Errorf("expected ClientID=%d after update, got %v", cid, q.ClientID)
	}
	if q.ClientCompanyName != "Original Co" || q.ClientAddress != "ul. Stara 10" || q.ClientVatID != "PL1112223334" || q.ClientContactName != "Piotr" || q.ClientEmail != "piotr@orig.pl" || q.ClientPhone != "123-456" {
		t.Errorf("quote snapshot mutated after client update: %+v", q)
	}

	// Delete client — ON DELETE SET NULL clears client_id, preserves all snapshot fields.
	if err := s.DeleteClient(ctx, u.ID, int(cid)); err != nil {
		t.Fatalf("DeleteClient: %v", err)
	}
	qAfter, err := s.GetQuote(ctx, int(qid), u.ID)
	if err != nil {
		t.Fatalf("GetQuote after client delete: %v", err)
	}
	if qAfter.ClientID != nil {
		t.Errorf("expected ClientID=nil after delete, got %v", *qAfter.ClientID)
	}
	if qAfter.ClientCompanyName != "Original Co" || qAfter.ClientAddress != "ul. Stara 10" || qAfter.ClientVatID != "PL1112223334" {
		t.Errorf("quote snapshot lost after client delete: %+v", qAfter)
	}
	qv, _, err := s.GetQuoteVersionItems(ctx, int(qid), 1, u.ID)
	if err != nil {
		t.Fatalf("GetQuoteVersionItems after delete: %v", err)
	}
	if qv.ClientID != nil || qv.ClientCompanyName != "Original Co" {
		t.Errorf("quote_version snapshot unexpected after delete: %+v", qv)
	}
	dm, err := s.GetDraftMeta(ctx, u.ID)
	if err != nil || dm == nil || dm.ClientID != nil || dm.ClientCompanyName != "Original Co" {
		t.Errorf("draft_meta unexpected after delete: %+v err=%v", dm, err)
	}
}

func TestCrossUserSharingClientIDIsolation(t *testing.T) {
	s := newTestDB(t)
	ctx := context.Background()

	owner := seedUser(t, s, "owner_sh@test.com", "pass", false)
	editor := seedUser(t, s, "editor_sh@test.com", "pass", false)

	ownerCID, err := s.CreateClient(ctx, owner.ID, model.Client{CompanyName: "Owner Client", VatID: "PL1000000001"})
	if err != nil {
		t.Fatalf("CreateClient owner: %v", err)
	}
	editorCID, err := s.CreateClient(ctx, editor.ID, model.Client{CompanyName: "Editor Client", VatID: "PL2000000002"})
	if err != nil {
		t.Fatalf("CreateClient editor: %v", err)
	}
	ownerClient, _ := s.GetClient(ctx, owner.ID, int(ownerCID))
	editorClientID := int(editorCID)

	qid, err := s.CreateQuoteTx(ctx, QuoteSaveInput{
		UserID:      owner.ID,
		Name:        "Shared Client Quote",
		Client:      ownerClient.Snapshot(),
		QuoteNumber: "QN-SH-CL",
		VATRate:     23,
		TotalValue:  100,
		TotalVAT:    123,
		Items:       []model.DBRecord{{Name: "Item", Value: "100.00", Quantity: 1, Markup: "0.00"}},
	})
	if err != nil {
		t.Fatalf("CreateQuoteTx: %v", err)
	}
	if _, err := s.ShareQuote(ctx, int(qid), owner.ID, editor.ID, model.SharePermissionEdit); err != nil {
		t.Fatalf("ShareQuote: %v", err)
	}

	// Loading shared quote into editor's draft clears client_id but preserves snapshot text.
	if _, err := s.LoadQuoteToDraftTx(ctx, int(qid), editor.ID); err != nil {
		t.Fatalf("LoadQuoteToDraftTx: %v", err)
	}
	dm, err := s.GetDraftMeta(ctx, editor.ID)
	if err != nil || dm == nil {
		t.Fatalf("GetDraftMeta editor: %+v err=%v", dm, err)
	}
	if dm.ClientID != nil || dm.ClientCompanyName != "Owner Client" || dm.ClientVatID != "PL1000000001" {
		t.Errorf("shared draft meta leaked client_id or lost snapshot: %+v", dm)
	}

	// Editor saves v2 with unchanged client details (even if passing editor's own client_id): owner's client_id must be preserved.
	unchangedSnap := ownerClient.Snapshot()
	unchangedSnap.ClientID = &editorClientID
	if _, err := s.SaveNewQuoteVersionTx(ctx, int(qid), QuoteSaveInput{
		UserID:     editor.ID,
		Name:       "Shared Client Quote",
		Client:     unchangedSnap,
		VATRate:    23,
		TotalValue: 110,
		TotalVAT:   135.3,
		Items:      []model.DBRecord{{Name: "Item", Value: "110.00", Quantity: 1, Markup: "0.00"}},
	}); err != nil {
		t.Fatalf("SaveNewQuoteVersionTx unchanged: %v", err)
	}
	qV2, _ := s.GetQuote(ctx, int(qid), owner.ID)
	if qV2.ClientID == nil || *qV2.ClientID != int(ownerCID) {
		t.Errorf("expected owner's ClientID=%d preserved on unchanged shared edit, got %v", ownerCID, qV2.ClientID)
	}

	// Editor saves v3 changing client details: client_id must be cleared (never linked to editor's client).
	changedSnap := model.ClientSnapshot{ClientID: &editorClientID, CompanyName: "Editor Client", VatID: "PL2000000002"}
	if _, err := s.SaveNewQuoteVersionTx(ctx, int(qid), QuoteSaveInput{
		UserID:     editor.ID,
		Name:       "Shared Client Quote",
		Client:     changedSnap,
		VATRate:    23,
		TotalValue: 120,
		TotalVAT:   147.6,
		Items:      []model.DBRecord{{Name: "Item", Value: "120.00", Quantity: 1, Markup: "0.00"}},
	}); err != nil {
		t.Fatalf("SaveNewQuoteVersionTx changed: %v", err)
	}
	qV3, _ := s.GetQuote(ctx, int(qid), owner.ID)
	if qV3.ClientID != nil || qV3.ClientCompanyName != "Editor Client" {
		t.Errorf("expected ClientID=nil after shared client change, got %+v", qV3)
	}

	// CopyQuote to another user clears client_id while preserving snapshot text.
	ownerQ2, _ := s.CreateQuoteTx(ctx, QuoteSaveInput{
		UserID:      owner.ID,
		Name:        "Owner Q2",
		Client:      ownerClient.Snapshot(),
		QuoteNumber: "QN-SH-CL2",
		VATRate:     23,
		TotalValue:  50,
		TotalVAT:    61.5,
	})
	copiedID, err := s.CopyQuote(ctx, int(ownerQ2), editor.ID)
	if err != nil {
		t.Fatalf("CopyQuote: %v", err)
	}
	copied, _ := s.GetQuote(ctx, int(copiedID), editor.ID)
	if copied.ClientID != nil || copied.ClientCompanyName != "Owner Client" || copied.ClientVatID != "PL1000000001" {
		t.Errorf("CopyQuote cross-user leaked client_id or lost snapshot: %+v", copied)
	}
}

func TestImportClientsFromLegacyQuotesTx(t *testing.T) {
	s := newTestDB(t)
	ctx := context.Background()

	u := seedUser(t, s, "impcl@test.com", "pass", false)

	// Existing client with different case should be reused without duplicate.
	existingID, err := s.CreateClient(ctx, u.ID, model.Client{CompanyName: "Existing Co"})
	if err != nil {
		t.Fatalf("CreateClient existing: %v", err)
	}

	seed := func(name, client string) {
		if _, err := s.CreateQuoteTx(ctx, QuoteSaveInput{
			UserID:  u.ID,
			Name:    name,
			Client:  model.ClientSnapshot{CompanyName: client},
			VATRate: 23,
		}); err != nil {
			t.Fatalf("seed quote %s: %v", name, err)
		}
	}
	seed("Q1", "Alpha Sp. z o.o.")
	seed("Q2", "alpha sp. z o.o.")
	seed("Q3", "existing co")
	seed("Q4", "Nazwa Firmy Klienta")
	seed("Q5", "N/A")
	seed("Q6", "")
	seed("Q7", "Śląskie Centrum")
	seed("Q8", "śląskie centrum")

	ignored := []string{"Nazwa Firmy Klienta", "Client Company Name", "N/A"}
	count, err := s.CountUnlinkedLegacyQuoteClients(ctx, u.ID, ignored)
	if err != nil || count != 3 {
		t.Fatalf("CountUnlinkedLegacyQuoteClients = %d err=%v, want 3", count, err)
	}

	created, linked, err := s.ImportClientsFromLegacyQuotesTx(ctx, u.ID, ignored)
	if err != nil {
		t.Fatalf("ImportClientsFromLegacyQuotesTx: %v", err)
	}
	if created != 2 || linked != 5 {
		t.Errorf("created=%d linked=%d, want created=2 linked=5", created, linked)
	}

	clients, err := s.ListClients(ctx, u.ID, "")
	if err != nil || len(clients) != 3 {
		t.Fatalf("expected 3 clients after import, got %+v err=%v", clients, err)
	}

	quotes, _ := s.GetAllQuotes(ctx, u.ID)
	var q7CID, q8CID *int
	for _, q := range quotes {
		if q.Name == "Q3" && (q.ClientID == nil || *q.ClientID != int(existingID)) {
			t.Errorf("Q3 should be linked to existing client %d, got %v", existingID, q.ClientID)
		}
		if (q.Name == "Q4" || q.Name == "Q5" || q.Name == "Q6") && q.ClientID != nil {
			t.Errorf("placeholder/empty quote %s should remain unlinked, got %v", q.Name, *q.ClientID)
		}
		if q.Name == "Q7" {
			q7CID = q.ClientID
		}
		if q.Name == "Q8" {
			q8CID = q.ClientID
		}
	}
	if q7CID == nil || q8CID == nil || *q7CID != *q8CID {
		t.Errorf("Polish diacritic quotes Q7 (%v) and Q8 (%v) should share the same non-nil ClientID", q7CID, q8CID)
	}

	rem, err := s.CountUnlinkedLegacyQuoteClients(ctx, u.ID, ignored)
	if err != nil || rem != 0 {
		t.Errorf("remaining unlinked legacy clients = %d err=%v, want 0", rem, err)
	}
}
