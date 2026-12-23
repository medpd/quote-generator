package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
)

func TestQuoteShares_CRUDAndPermissionMatrix(t *testing.T) {
	s := newTestDB(t)
	ctx := context.Background()

	owner := seedUser(t, s, "owner@test.com", "pass", false)
	viewer := seedUser(t, s, "viewer@test.com", "pass", false)
	editor := seedUser(t, s, "editor@test.com", "pass", false)
	stranger := seedUser(t, s, "stranger@test.com", "pass", false)

	items := []model.DBRecord{
		{Name: "Shared Item", Value: "100.00", Quantity: 2, Markup: "10.00", Comments: "note", Gwarancja: "12 mies."},
	}
	qid := int(seedQuote(t, s, owner.ID, "Collab Offer", items))
	origQuote, err := s.GetOwnedQuote(ctx, qid, owner.ID)
	if err != nil {
		t.Fatalf("GetOwnedQuote: %v", err)
	}
	if origQuote.ShareCount != 0 {
		t.Fatalf("initial ShareCount = %d, want 0", origQuote.ShareCount)
	}

	// Self-share and invalid permission rejected.
	if _, err := s.ShareQuote(ctx, qid, owner.ID, owner.ID, model.SharePermissionView); !errors.Is(err, ErrShareSelf) {
		t.Errorf("self share err = %v, want ErrShareSelf", err)
	}
	if _, err := s.ShareQuote(ctx, qid, owner.ID, viewer.ID, "admin"); err == nil {
		t.Error("expected error for invalid permission")
	}
	// Non-owner cannot share.
	if _, err := s.ShareQuote(ctx, qid, stranger.ID, viewer.ID, model.SharePermissionView); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("non-owner share err = %v, want sql.ErrNoRows", err)
	}

	// Nonexistent target user rejected.
	if _, err := s.ShareQuote(ctx, qid, owner.ID, 99999, model.SharePermissionView); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("missing target user share err = %v, want sql.ErrNoRows", err)
	}

	// Share with viewer (view) and editor (view first, then upgrade to edit).
	updated, err := s.ShareQuote(ctx, qid, owner.ID, viewer.ID, model.SharePermissionView)
	if err != nil || updated {
		t.Fatalf("ShareQuote viewer = (%v, %v), want (false, nil)", updated, err)
	}
	updated, err = s.ShareQuote(ctx, qid, owner.ID, editor.ID, model.SharePermissionView)
	if err != nil || updated {
		t.Fatalf("ShareQuote editor initial = (%v, %v), want (false, nil)", updated, err)
	}
	updated, err = s.ShareQuote(ctx, qid, owner.ID, editor.ID, model.SharePermissionEdit)
	if err != nil || !updated {
		t.Fatalf("ShareQuote editor upgrade = (%v, %v), want (true, nil)", updated, err)
	}

	// ShareCount reflected in GetAllQuotes and GetOwnedQuote.
	ownedList, err := s.GetAllQuotes(ctx, owner.ID)
	if err != nil || len(ownedList) != 1 || ownedList[0].ShareCount != 2 {
		t.Fatalf("GetAllQuotes owner = %+v (err=%v), want 1 quote with ShareCount=2", ownedList, err)
	}
	if _, err := s.GetOwnedQuote(ctx, qid, editor.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("editor GetOwnedQuote err = %v, want sql.ErrNoRows", err)
	}
	shares, err := s.GetQuoteShares(ctx, qid, owner.ID)
	if err != nil || len(shares) != 2 {
		t.Fatalf("GetQuoteShares = (%d, %v), want 2 shares", len(shares), err)
	}

	// Shared listings and counts.
	if c, err := s.CountSharedQuotesWithUser(ctx, viewer.ID); err != nil || c != 1 {
		t.Errorf("viewer CountSharedQuotesWithUser = (%d, %v), want (1, nil)", c, err)
	}
	if c, err := s.CountSharedQuotesWithUser(ctx, stranger.ID); err != nil || c != 0 {
		t.Errorf("stranger CountSharedQuotesWithUser = (%d, %v), want (0, nil)", c, err)
	}
	sharedViewer, err := s.GetSharedQuotesWithUser(ctx, viewer.ID)
	if err != nil || len(sharedViewer) != 1 || sharedViewer[0].OwnerEmail != owner.Email || sharedViewer[0].Permission != model.SharePermissionView {
		t.Fatalf("GetSharedQuotesWithUser viewer = %+v err=%v", sharedViewer, err)
	}

	// Read access matrix.
	for _, u := range []*model.User{owner, viewer, editor} {
		q, err := s.GetQuote(ctx, qid, u.ID)
		if err != nil || q.ID != qid {
			t.Errorf("GetQuote for %s failed: %v", u.Email, err)
		}
		gotItems, err := s.GetQuoteItems(ctx, qid, u.ID)
		if err != nil || len(gotItems) != 1 {
			t.Errorf("GetQuoteItems for %s = (%d, %v), want (1, nil)", u.Email, len(gotItems), err)
		}
		vers, err := s.GetQuoteVersions(ctx, qid, u.ID)
		if err != nil || len(vers) != 1 {
			t.Errorf("GetQuoteVersions for %s = (%d, %v), want (1, nil)", u.Email, len(vers), err)
		}
	}
	if _, err := s.GetQuote(ctx, qid, stranger.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("stranger GetQuote err = %v, want sql.ErrNoRows", err)
	}
	if _, err := s.GetQuoteItems(ctx, qid, stranger.ID); err == nil {
		t.Error("stranger GetQuoteItems should fail")
	}

	// Viewer cannot load, version-edit, or change status.
	if _, err := s.LoadQuoteToDraftTx(ctx, qid, viewer.ID); !errors.Is(err, ErrQuoteReadOnly) {
		t.Errorf("viewer LoadQuoteToDraftTx err = %v, want ErrQuoteReadOnly", err)
	}
	if _, err := s.SaveNewQuoteVersionTx(ctx, qid, QuoteSaveInput{
		UserID:     viewer.ID,
		Name:       "Collab Offer",
		Client:     model.ClientSnapshot{CompanyName: "TestClient"},
		VATRate:    23,
		TotalValue: 100,
		TotalVAT:   123,
		Items:      items,
	}); !errors.Is(err, ErrQuoteReadOnly) {
		t.Errorf("viewer SaveNewQuoteVersionTx err = %v, want ErrQuoteReadOnly", err)
	}
	if err := s.UpdateQuoteStatus(ctx, qid, viewer.ID, model.QuoteStatusWon); !errors.Is(err, ErrQuoteReadOnly) {
		t.Errorf("viewer UpdateQuoteStatus err = %v, want ErrQuoteReadOnly", err)
	}

	// Stranger gets sql.ErrNoRows for status update and load.
	if err := s.UpdateQuoteStatus(ctx, qid, stranger.ID, model.QuoteStatusWon); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("stranger UpdateQuoteStatus err = %v, want sql.ErrNoRows", err)
	}
	if _, err := s.LoadQuoteToDraftTx(ctx, qid, stranger.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("stranger LoadQuoteToDraftTx err = %v, want sql.ErrNoRows", err)
	}

	// Editor can load quote into draft and GetDraftMeta exposes owner email & IsSharedSource.
	if _, err := s.LoadQuoteToDraftTx(ctx, qid, editor.ID); err != nil {
		t.Fatalf("editor LoadQuoteToDraftTx: %v", err)
	}
	dm, err := s.GetDraftMeta(ctx, editor.ID)
	if err != nil || dm == nil {
		t.Fatalf("editor GetDraftMeta = (%+v, %v)", dm, err)
	}
	if !dm.IsSharedSource || dm.SourceOwnerEmail != owner.Email || dm.SourceVersion != 1 || dm.SourceQuoteID != qid {
		t.Errorf("unexpected editor DraftMeta: %+v", dm)
	}

	// Editor saves new version v2 -> ownership, quote_number, and shares remain intact; editor draft cleared.
	v2Items := []model.DBRecord{
		{Name: "Shared Item V2", Value: "150.00", Quantity: 1, Markup: "0.00"},
	}
	newVer, err := s.SaveNewQuoteVersionTx(ctx, qid, QuoteSaveInput{
		UserID:     editor.ID,
		Name:       "Collab Offer",
		Client:     model.ClientSnapshot{CompanyName: "Updated Client"},
		VATRate:    model.DefaultVATRate,
		TotalValue: 150,
		TotalVAT:   184.5,
		Items:      v2Items,
	})
	if err != nil || newVer != 2 {
		t.Fatalf("editor SaveNewQuoteVersionTx = (%d, %v), want (2, nil)", newVer, err)
	}
	afterQuote, err := s.GetOwnedQuote(ctx, qid, owner.ID)
	if err != nil {
		t.Fatalf("owner GetOwnedQuote after editor v2: %v", err)
	}
	if afterQuote.UserID != owner.ID || afterQuote.QuoteNumber != origQuote.QuoteNumber || afterQuote.Version != 2 || afterQuote.ShareCount != 2 {
		t.Errorf("quote integrity broken after collab edit: %+v", afterQuote)
	}
	if editorDraft, _ := s.GetAll(ctx, editor.ID); len(editorDraft) != 0 {
		t.Errorf("editor draft should be cleared after SaveNewQuoteVersionTx, got %d items", len(editorDraft))
	}

	// Editor can change status to won, then archived blocks load.
	if err := s.UpdateQuoteStatus(ctx, qid, editor.ID, model.QuoteStatusWon); err != nil {
		t.Fatalf("editor UpdateQuoteStatus(won): %v", err)
	}
	if err := s.UpdateQuoteStatus(ctx, qid, editor.ID, model.QuoteStatusArchived); err != nil {
		t.Fatalf("editor UpdateQuoteStatus(archived): %v", err)
	}
	if _, err := s.LoadQuoteToDraftTx(ctx, qid, editor.ID); !errors.Is(err, ErrQuoteArchived) {
		t.Errorf("editor LoadQuoteToDraftTx archived err = %v, want ErrQuoteArchived", err)
	}
	if err := s.UpdateQuoteStatus(ctx, qid, owner.ID, model.QuoteStatusActive); err != nil {
		t.Fatalf("owner restore status: %v", err)
	}

	// Editor cannot delete owner's quote.
	if err := s.DeleteQuote(ctx, qid, editor.ID); err != nil {
		t.Fatalf("DeleteQuote unexpected error: %v", err)
	}
	if _, err := s.GetOwnedQuote(ctx, qid, owner.ID); err != nil {
		t.Fatal("editor must not be able to delete owner's quote")
	}

	// Editor leaves share after loading -> clears draft_meta.source_quote_id.
	if _, err := s.LoadQuoteToDraftTx(ctx, qid, editor.ID); err != nil {
		t.Fatalf("editor LoadQuoteToDraftTx before leave: %v", err)
	}
	if err := s.LeaveSharedQuote(ctx, qid, editor.ID); err != nil {
		t.Fatalf("editor LeaveSharedQuote: %v", err)
	}
	if dmAfter, _ := s.GetDraftMeta(ctx, editor.ID); dmAfter == nil || dmAfter.SourceQuoteID != 0 {
		t.Errorf("draft_meta.source_quote_id should be reset to 0 on leave, got %+v", dmAfter)
	}
	if _, err := s.GetQuote(ctx, qid, editor.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("editor access after leave err = %v, want sql.ErrNoRows", err)
	}

	// Owner unshares viewer and gets email back.
	revokedEmail, err := s.UnshareQuote(ctx, qid, owner.ID, viewer.ID)
	if err != nil || revokedEmail != viewer.Email {
		t.Fatalf("UnshareQuote = (%q, %v), want (%q, nil)", revokedEmail, err, viewer.Email)
	}
	if _, err := s.UnshareQuote(ctx, qid, owner.ID, viewer.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("second UnshareQuote err = %v, want sql.ErrNoRows", err)
	}
}

func TestQuoteShares_CascadesOnQuoteAndUserDelete(t *testing.T) {
	s := newTestDB(t)
	ctx := context.Background()

	owner := seedUser(t, s, "casc_owner@test.com", "pass", false)
	u1 := seedUser(t, s, "casc_u1@test.com", "pass", false)
	u2 := seedUser(t, s, "casc_u2@test.com", "pass", false)

	q1 := int(seedQuote(t, s, owner.ID, "Cascade Quote 1", nil))
	q2 := int(seedQuote(t, s, owner.ID, "Cascade Quote 2", nil))

	if _, err := s.ShareQuote(ctx, q1, owner.ID, u1.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote q1->u1: %v", err)
	}
	if _, err := s.ShareQuote(ctx, q1, owner.ID, u2.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote q1->u2: %v", err)
	}
	if _, err := s.ShareQuote(ctx, q2, owner.ID, u1.ID, model.SharePermissionEdit); err != nil {
		t.Fatalf("ShareQuote q2->u1: %v", err)
	}

	// Deleting q1 removes its shares only.
	if err := s.DeleteQuote(ctx, q1, owner.ID); err != nil {
		t.Fatalf("DeleteQuote q1: %v", err)
	}
	if c, _ := s.CountSharedQuotesWithUser(ctx, u2.ID); c != 0 {
		t.Errorf("u2 share count after deleting q1 = %d, want 0", c)
	}
	if c, _ := s.CountSharedQuotesWithUser(ctx, u1.ID); c != 1 {
		t.Errorf("u1 share count after deleting q1 = %d, want 1", c)
	}

	// Deleting u1 cascades its share row on q2.
	if err := s.DeleteUser(ctx, u1.ID); err != nil {
		t.Fatalf("DeleteUser u1: %v", err)
	}
	shares, err := s.GetQuoteShares(ctx, q2, owner.ID)
	if err != nil || len(shares) != 0 {
		t.Errorf("q2 shares after deleting u1 = (%d, %v), want (0, nil)", len(shares), err)
	}
}
