package server

import (
	"context"
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
	storePkg "github.com/medpd/quote-generator/internal/store"
)

func TestSaveQuoteHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "sq@test.com", "pass", false)
	handler := app.routes()

	seedRecord(t, store, u.ID, "Widget", "100", 2, "10")

	req := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=Test+Quote"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/quotes" {
		t.Errorf("Location = %q, want /quotes", loc)
	}

	quotes, _ := store.GetAllQuotes(context.Background(), u.ID)
	if len(quotes) != 1 {
		t.Fatalf("expected 1 quote, got %d", len(quotes))
	}
	if quotes[0].Name != "Test Quote" {
		t.Errorf("Name = %q, want Test Quote", quotes[0].Name)
	}

	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 0 {
		t.Error("draft should be cleared after saving quote")
	}
}

func TestSaveQuoteHandler_EmptyDraft(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "sq2@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/save-quote", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	quotes, _ := store.GetAllQuotes(context.Background(), u.ID)
	if len(quotes) != 0 {
		t.Error("no quote should be created from empty draft")
	}
}

func TestQuotesHandler(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "ql@test.com", "pass", false)
	handler := app.routes()

	if _, err := store.CreateQuoteTx(context.Background(), storePkg.QuoteSaveInput{
		UserID:      u.ID,
		Name:        "Q1",
		Client:      model.ClientSnapshot{CompanyName: "C1"},
		VATRate:     model.DefaultVATRate,
		TotalValue:  100,
		TotalVAT:    123,
		TotalMarkup: 0,
	}); err != nil {
		t.Fatalf("CreateQuoteTx: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/quotes", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDeleteQuoteHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dq@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "X", Value: "10", Quantity: 1, Markup: "0"}}
	qid := seedQuote(t, store, u.ID, "Delete Me", items)

	req := httptest.NewRequest(http.MethodPost, "/delete-quote", strings.NewReader("quote_id="+strconv.Itoa(int(qid))))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	_, err := store.GetQuote(context.Background(), int(qid), u.ID)
	if err == nil {
		t.Error("quote should be deleted")
	}
}

func TestDuplicateQuoteHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dup@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "Copy", Value: "50", Quantity: 2, Markup: "5"}}
	qid := seedQuote(t, store, u.ID, "Original", items)

	req := httptest.NewRequest(http.MethodPost, "/duplicate-quote", strings.NewReader("quote_id="+strconv.Itoa(int(qid))))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	quotes, _ := store.GetAllQuotes(context.Background(), u.ID)
	if len(quotes) != 2 {
		t.Fatalf("expected 2 quotes after duplicate, got %d", len(quotes))
	}
}

func TestLoadQuoteHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "lq@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "Loaded", Value: "200", Quantity: 1, Markup: "15"}}
	qid := seedQuote(t, store, u.ID, "To Load", items)

	req := httptest.NewRequest(http.MethodPost, "/load-quote", strings.NewReader("quote_id="+strconv.Itoa(int(qid))))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/new" {
		t.Errorf("Location = %q, want /new", loc)
	}

	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 1 {
		t.Fatalf("expected 1 record in draft after load, got %d", len(records))
	}
	if records[0].Name != "Loaded" {
		t.Errorf("Name = %q, want Loaded", records[0].Name)
	}
}

func TestLoadQuoteHandler_ArchivedBlocked(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "lq_arch@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "Locked Item", Value: "200", Quantity: 1, Markup: "15"}}
	qid := int(seedQuote(t, store, u.ID, "Archived Quote", items))
	if err := store.UpdateQuoteStatus(context.Background(), qid, u.ID, model.QuoteStatusArchived); err != nil {
		t.Fatalf("UpdateQuoteStatus: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/load-quote", strings.NewReader("quote_id="+strconv.Itoa(qid)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	loc := w.Header().Get("Location")
	if !strings.HasPrefix(loc, "/quotes?error=") {
		t.Errorf("Location = %q, want redirect to /quotes?error=...", loc)
	}
	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 0 {
		t.Errorf("archived quote must not be loaded into draft, got %d draft records", len(records))
	}

	// Verify UI renders disabled button on /quotes for archived quote
	reqList := httptest.NewRequest(http.MethodGet, "/quotes", nil)
	attachSession(reqList, app, u)
	wList := httptest.NewRecorder()
	handler.ServeHTTP(wList, reqList)
	if !strings.Contains(wList.Body.String(), "Oferta zarchiwizowana") {
		t.Error("expected disabled edit tooltip on /quotes for archived quote")
	}
}

func TestExportQuotesCSVHandler(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "csv@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "Export Item", Value: "75", Quantity: 3, Markup: "10", Comments: "note", Gwarancja: "1 rok"}}
	seedQuote(t, store, u.ID, "CSV Quote", items)

	req := httptest.NewRequest(http.MethodGet, "/export-quotes-csv", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/csv") {
		t.Errorf("Content-Type = %q, want text/csv", ct)
	}

	reader := csv.NewReader(strings.NewReader(w.Body.String()))
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("CSV parse error: %v", err)
	}

	if len(records) < 2 {
		t.Fatalf("expected header + at least 1 data row, got %d rows", len(records))
	}
	if records[0][0] != "ID Oferty" {
		t.Errorf("header first col = %q, want ID Oferty", records[0][0])
	}
	if !strings.Contains(records[1][1], "CSV Quote") {
		t.Errorf("data row name = %q, want containing CSV Quote", records[1][1])
	}
}

func TestPrintQuoteHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "pr@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "Print Item", Value: "100", Quantity: 1, Markup: "0"}}
	qid := seedQuote(t, store, u.ID, "Print Quote", items)

	req := httptest.NewRequest(http.MethodGet, "/print-quote?id="+strconv.Itoa(int(qid)), nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if strings.Contains(body, "Internal Server Error") {
		t.Errorf("print response should not contain template error")
	}
	if !strings.Contains(body, "Print Item") || !strings.Contains(body, "</html>") {
		t.Errorf("print response incomplete")
	}
	if !strings.Contains(body, "Ważna do:") || !strings.Contains(body, "Ukryj Gwarancję") || !strings.Contains(body, "Całkowita kwota:") {
		t.Errorf("print response missing expected Polish labels")
	}
	if !strings.Contains(body, "Cena jdn. brutto") || !strings.Contains(body, "Wartość brutto") || !strings.Contains(body, "123,00\u00a0PLN") {
		t.Errorf("print response missing gross unit price and gross line value")
	}
	if !strings.Contains(body, "/print-quote-alt?id=") {
		t.Errorf("print response missing switcher link to alternative template")
	}
}

func TestPrintQuoteAltHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "pralt@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "Alt Print Item", Value: "100", Quantity: 2, Markup: "10", Gwarancja: "24 mies"}}
	qid := seedQuote(t, store, u.ID, "Alt Print Quote", items)

	req := httptest.NewRequest(http.MethodGet, "/print-quote-alt?id="+strconv.Itoa(int(qid)), nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if strings.Contains(body, "Internal Server Error") {
		t.Errorf("alt print response should not contain template error")
	}
	if !strings.Contains(body, "Alt Print Item") || !strings.Contains(body, "</html>") {
		t.Errorf("alt print response incomplete")
	}
	if !strings.Contains(body, "Oferta handlowa") || !strings.Contains(body, "Wartość oferty brutto") || !strings.Contains(body, "Razem brutto") {
		t.Errorf("alt print response missing expected editorial layout elements")
	}
	// Unit net with 10% markup = 110.00 -> unit gross = 135.30, line gross (qty 2) = 270.60
	if !strings.Contains(body, "Cena jdn. brutto") || !strings.Contains(body, "Wartość brutto") || !strings.Contains(body, "135,30\u00a0PLN") || !strings.Contains(body, "270,60\u00a0PLN") {
		t.Errorf("alt print response missing gross unit price and gross line value")
	}
	if !strings.Contains(body, "/print-quote?id=") {
		t.Errorf("alt print response missing switcher link back to classic template")
	}
}

func TestPrintQuoteAltHandler_InvalidAndNotFound(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "pralt_err@test.com", "pass", false)
	handler := app.routes()

	reqBad := httptest.NewRequest(http.MethodGet, "/print-quote-alt?id=abc", nil)
	attachSession(reqBad, app, u)
	wBad := httptest.NewRecorder()
	handler.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusBadRequest {
		t.Errorf("invalid id status = %d, want %d", wBad.Code, http.StatusBadRequest)
	}

	reqMissing := httptest.NewRequest(http.MethodGet, "/print-quote-alt?id=99999", nil)
	attachSession(reqMissing, app, u)
	wMissing := httptest.NewRecorder()
	handler.ServeHTTP(wMissing, reqMissing)
	if wMissing.Code != http.StatusNotFound {
		t.Errorf("not found status = %d, want %d", wMissing.Code, http.StatusNotFound)
	}
}

func TestPrintQuoteHandler_InvalidID(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "pr2@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/print-quote?id=abc", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestPrintQuoteHandler_NotFound(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "pr3@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/print-quote?id=99999", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestExportQuotesCSVHandler_FormulaSanitization(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "csv_sec@test.com", "pass", false)
	handler := app.routes()

	items := []model.DBRecord{{Name: "=CMD|' /C calc'!A0", Value: "10", Quantity: 1, Markup: "0"}}
	seedQuote(t, store, u.ID, "+EvilQuote", items)

	req := httptest.NewRequest(http.MethodGet, "/export-quotes-csv", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	reader := csv.NewReader(strings.NewReader(w.Body.String()))
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("CSV parse error: %v", err)
	}
	if records[1][1] != "'+EvilQuote" {
		t.Errorf("quote name not sanitized: %q", records[1][1])
	}
	if records[1][9] != "'=CMD|' /C calc'!A0" {
		t.Errorf("item name not sanitized: %q", records[1][9])
	}
	if records[1][15] != "Aktywna" {
		t.Errorf("CSV status column = %q, want Aktywna", records[1][15])
	}
}

func TestUpdateQuoteStatusHandler(t *testing.T) {
	app, store := newTestServer(t)
	u1 := seedUser(t, store, "ust1@test.com", "pass", false)
	u2 := seedUser(t, store, "ust2@test.com", "pass", false)
	handler := app.routes()

	qid := int(seedQuote(t, store, u1.ID, "Pipeline Quote", nil))

	t.Run("mark won and preserve filter redirect", func(t *testing.T) {
		form := "quote_id=" + strconv.Itoa(qid) + "&status=won&redirect_status=active"
		req := httptest.NewRequest(http.MethodPost, "/quote-status", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		attachSession(req, app, u1)

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusSeeOther)
		}
		if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/quotes?status=active&message=") {
			t.Errorf("Location = %q, want prefix /quotes?status=active&message=", loc)
		}
		q, _ := store.GetQuote(context.Background(), qid, u1.ID)
		if q.Status != model.QuoteStatusWon {
			t.Errorf("quote status = %q, want %q", q.Status, model.QuoteStatusWon)
		}
	})

	t.Run("mark archived from dashboard redirects back to /", func(t *testing.T) {
		form := "quote_id=" + strconv.Itoa(qid) + "&status=archived&redirect_to=dashboard"
		req := httptest.NewRequest(http.MethodPost, "/quote-status", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		attachSession(req, app, u1)

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
			t.Errorf("got status=%d loc=%q, want 303 to /", w.Code, w.Header().Get("Location"))
		}
		q, _ := store.GetQuote(context.Background(), qid, u1.ID)
		if q.Status != model.QuoteStatusArchived {
			t.Errorf("quote status = %q, want %q", q.Status, model.QuoteStatusArchived)
		}
	})

	t.Run("invalid status rejected", func(t *testing.T) {
		form := "quote_id=" + strconv.Itoa(qid) + "&status=bogus"
		req := httptest.NewRequest(http.MethodPost, "/quote-status", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		attachSession(req, app, u1)

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if !strings.Contains(w.Header().Get("Location"), "error=") {
			t.Errorf("expected error flash redirect, got %q", w.Header().Get("Location"))
		}
	})

	t.Run("cross-user update rejected", func(t *testing.T) {
		form := "quote_id=" + strconv.Itoa(qid) + "&status=active"
		req := httptest.NewRequest(http.MethodPost, "/quote-status", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		attachSession(req, app, u2)

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		q, _ := store.GetQuote(context.Background(), qid, u1.ID)
		if q.Status != model.QuoteStatusArchived {
			t.Errorf("other user modified quote status to %q", q.Status)
		}
	})
}

func TestQuotesHandler_StatusFilter(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "qfilt@test.com", "pass", false)
	handler := app.routes()

	qActive := int(seedQuote(t, store, u.ID, "OfferActive", nil))
	qWon := int(seedQuote(t, store, u.ID, "OfferWon", nil))
	qArch := int(seedQuote(t, store, u.ID, "OfferArchived", nil))
	_ = qActive
	_ = store.UpdateQuoteStatus(context.Background(), qWon, u.ID, model.QuoteStatusWon)
	_ = store.UpdateQuoteStatus(context.Background(), qArch, u.ID, model.QuoteStatusArchived)

	req := httptest.NewRequest(http.MethodGet, "/quotes?status=won", nil)
	attachSession(req, app, u)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "OfferWon") {
		t.Error("expected OfferWon in ?status=won view")
	}
	if strings.Contains(body, "OfferActive") || strings.Contains(body, "OfferArchived") {
		t.Error("unexpected non-won offers in ?status=won view")
	}
}

func TestSaveQuoteHandler_SameNameCreatesNewVersionWithSameID(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "ver_h@test.com", "pass", false)
	handler := app.routes()

	// Step 1: Save initial quote v1
	seedRecord(t, store, u.ID, "Item V1", "100.00", 1, "0.00")
	req1 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=Projekt+Alpha&client_company_name=ACME"))
	req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req1, app, u)
	w1 := httptest.NewRecorder()
	handler.ServeHTTP(w1, req1)
	if w1.Code != http.StatusSeeOther {
		t.Fatalf("save v1 status = %d, want 303", w1.Code)
	}

	quotes, _ := store.GetAllQuotes(context.Background(), u.ID)
	if len(quotes) != 1 || quotes[0].Version != 1 {
		t.Fatalf("expected 1 quote at v1, got %+v", quotes)
	}
	origID := quotes[0].ID

	// Step 2: Load quote into draft — verify /new pre-fills name and shows editing banner
	loadReq := httptest.NewRequest(http.MethodPost, "/load-quote", strings.NewReader("quote_id="+strconv.Itoa(origID)))
	loadReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(loadReq, app, u)
	loadW := httptest.NewRecorder()
	handler.ServeHTTP(loadW, loadReq)
	if loadW.Code != http.StatusSeeOther {
		t.Fatalf("load status = %d, want 303", loadW.Code)
	}

	idxReq := httptest.NewRequest(http.MethodGet, "/new", nil)
	attachSession(idxReq, app, u)
	idxW := httptest.NewRecorder()
	handler.ServeHTTP(idxW, idxReq)
	if !strings.Contains(idxW.Body.String(), `value="Projekt Alpha"`) || !strings.Contains(idxW.Body.String(), "Edytujesz ofertę") {
		t.Error("/new should pre-fill loaded quote name and show editing banner")
	}

	// Add a second item to draft and save WITHOUT changing the name
	seedRecord(t, store, u.ID, "Item V2 Extra", "200.00", 1, "0.00")
	req2 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=Projekt+Alpha&client_company_name=ACME"))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req2, app, u)
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	if w2.Code != http.StatusSeeOther {
		t.Fatalf("save v2 status = %d, want 303", w2.Code)
	}

	quotes, _ = store.GetAllQuotes(context.Background(), u.ID)
	if len(quotes) != 1 {
		t.Fatalf("expected still 1 quote (same ID), got %d", len(quotes))
	}
	if quotes[0].ID != origID || quotes[0].Version != 2 {
		t.Errorf("expected same ID %d at v2, got ID=%d v%d", origID, quotes[0].ID, quotes[0].Version)
	}

	// Step 3: Verify version history page and printing historical v1 vs v2
	verReq := httptest.NewRequest(http.MethodGet, "/quote-versions?id="+strconv.Itoa(origID), nil)
	attachSession(verReq, app, u)
	verW := httptest.NewRecorder()
	handler.ServeHTTP(verW, verReq)
	if verW.Code != http.StatusOK || !strings.Contains(verW.Body.String(), "v2") || !strings.Contains(verW.Body.String(), "v1") {
		t.Errorf("quote versions page failed: status=%d", verW.Code)
	}

	p1Req := httptest.NewRequest(http.MethodGet, "/print-quote?id="+strconv.Itoa(origID)+"&version=1", nil)
	attachSession(p1Req, app, u)
	p1W := httptest.NewRecorder()
	handler.ServeHTTP(p1W, p1Req)
	if p1W.Code != http.StatusOK || !strings.Contains(p1W.Body.String(), "Item V1") || strings.Contains(p1W.Body.String(), "Item V2 Extra") {
		t.Errorf("printing v1 should only include v1 items")
	}

	// Step 4: Load v2 and save WITH A DIFFERENT NAME -> creates a brand-new quote (new ID, v1)
	loadReq2 := httptest.NewRequest(http.MethodPost, "/load-quote", strings.NewReader("quote_id="+strconv.Itoa(origID)))
	loadReq2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(loadReq2, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), loadReq2)

	req3 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=Projekt+Beta&client_company_name=ACME"))
	req3.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req3, app, u)
	w3 := httptest.NewRecorder()
	handler.ServeHTTP(w3, req3)
	if w3.Code != http.StatusSeeOther {
		t.Fatalf("save renamed quote status = %d, want 303", w3.Code)
	}

	quotes, _ = store.GetAllQuotes(context.Background(), u.ID)
	if len(quotes) != 2 {
		t.Fatalf("expected 2 quotes after saving with new name, got %d", len(quotes))
	}
}

func TestSaveQuoteHandler_SameNameArchivedRejected(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "ver_arch@test.com", "pass", false)
	handler := app.routes()

	qid := int(seedQuote(t, store, u.ID, "Locked Name", []model.DBRecord{{Name: "Old", Value: "10", Quantity: 1, Markup: "0"}}))
	_ = store.UpdateQuoteStatus(context.Background(), qid, u.ID, model.QuoteStatusArchived)

	seedRecord(t, store, u.ID, "New Attempt", "20.00", 1, "0.00")
	req := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=Locked+Name"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/new?error=") {
		t.Errorf("expected redirect to /new?error=..., got status=%d loc=%q", w.Code, w.Header().Get("Location"))
	}
	q, _ := store.GetQuote(context.Background(), qid, u.ID)
	if q.Version != 1 {
		t.Errorf("archived quote must remain at v1, got v%d", q.Version)
	}
}

func TestConfigurableVAT_EndToEndSnapshotAndVersioning(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "vat_e2e@test.com", "pass", false)
	handler := app.routes()
	ctx := context.Background()

	// 1. Configure user's default VAT to 8% in settings
	setReq := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader("your_company_name=MojaFirma&client_company_name=Klient&default_vat_rate=8"))
	setReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(setReq, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), setReq)

	// 2. Add an item (100.00 net, qty 1, markup 0%) and save quote v1 (inherits 8%)
	seedRecord(t, store, u.ID, "Usługa 8%", "100.00", 1, "0.00")
	save1 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=Oferta+VAT&client_company_name=Klient"))
	save1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(save1, app, u)
	wSave1 := httptest.NewRecorder()
	handler.ServeHTTP(wSave1, save1)
	if wSave1.Code != http.StatusSeeOther {
		t.Fatalf("save v1 status = %d, want 303", wSave1.Code)
	}

	quotes, _ := store.GetAllQuotes(ctx, u.ID)
	if len(quotes) != 1 {
		t.Fatalf("expected 1 quote, got %d", len(quotes))
	}
	qid := quotes[0].ID
	if !approxEqual(quotes[0].VATRate, 8) || !approxEqual(quotes[0].TotalValueWithVAT, 108.00) {
		t.Fatalf("v1 quote VAT mismatch: vat=%.2f gross=%.2f, want 8%% / 108.00", quotes[0].VATRate, quotes[0].TotalValueWithVAT)
	}

	// 3. Change user's default VAT to 23% — must NOT alter saved quote when printed
	setReq2 := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader("your_company_name=MojaFirma&client_company_name=Klient&default_vat_rate=23"))
	setReq2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(setReq2, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), setReq2)

	for _, path := range []string{
		"/print-quote?id=" + strconv.Itoa(qid),
		"/print-quote-alt?id=" + strconv.Itoa(qid),
	} {
		pReq := httptest.NewRequest(http.MethodGet, path, nil)
		attachSession(pReq, app, u)
		pW := httptest.NewRecorder()
		handler.ServeHTTP(pW, pReq)
		if pW.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, pW.Code)
		}
		body := pW.Body.String()
		if !strings.Contains(body, "VAT (8%)") || !strings.Contains(body, "108,00\u00a0PLN") {
			t.Errorf("GET %s should render immutable 8%% VAT and 108,00 PLN", path)
		}
	}

	// 4. CSV export includes VAT column with 8%
	csvReq := httptest.NewRequest(http.MethodGet, "/export-quotes-csv", nil)
	attachSession(csvReq, app, u)
	csvW := httptest.NewRecorder()
	handler.ServeHTTP(csvW, csvReq)
	if !strings.Contains(csvW.Body.String(), "Stawka VAT %") {
		t.Error("CSV export missing Stawka VAT % header")
	}

	// 5. Load v1 back into draft -> draft VAT must restore 8% (not user default 23%)
	loadReq := httptest.NewRequest(http.MethodPost, "/load-quote", strings.NewReader("quote_id="+strconv.Itoa(qid)))
	loadReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(loadReq, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), loadReq)

	if got := app.activeDraftVATRate(ctx, u.ID); !approxEqual(got, 8) {
		t.Fatalf("loaded draft VAT = %v, want 8", got)
	}

	// 6. Change draft VAT to 0% and save same quote name -> creates v2 at 0%
	vatReq := httptest.NewRequest(http.MethodPost, "/draft-vat", strings.NewReader("vat_rate=0"))
	vatReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(vatReq, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), vatReq)

	save2 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=Oferta+VAT&client_company_name=Klient&vat_rate=0"))
	save2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(save2, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), save2)

	qUpdated, _ := store.GetQuote(ctx, qid, u.ID)
	if qUpdated.Version != 2 || !approxEqual(qUpdated.VATRate, 0) || !approxEqual(qUpdated.TotalValueWithVAT, 100.00) {
		t.Fatalf("v2 quote mismatch: ver=%d vat=%.2f gross=%.2f", qUpdated.Version, qUpdated.VATRate, qUpdated.TotalValueWithVAT)
	}

	// 7. Printing historical v1 shows 8% / 108,00, while v2 shows 0% / 100,00
	pV1Req := httptest.NewRequest(http.MethodGet, "/print-quote?id="+strconv.Itoa(qid)+"&version=1", nil)
	attachSession(pV1Req, app, u)
	pV1W := httptest.NewRecorder()
	handler.ServeHTTP(pV1W, pV1Req)
	if !strings.Contains(pV1W.Body.String(), "VAT (8%)") || !strings.Contains(pV1W.Body.String(), "108,00\u00a0PLN") {
		t.Error("printing historical v1 should show 8% VAT and 108,00 PLN")
	}

	pV2Req := httptest.NewRequest(http.MethodGet, "/print-quote?id="+strconv.Itoa(qid)+"&version=2", nil)
	attachSession(pV2Req, app, u)
	pV2W := httptest.NewRecorder()
	handler.ServeHTTP(pV2W, pV2Req)
	if !strings.Contains(pV2W.Body.String(), "VAT (0%)") || !strings.Contains(pV2W.Body.String(), "100,00\u00a0PLN") {
		t.Error("printing v2 should show 0% VAT and 100,00 PLN")
	}
}

func TestPrintAndCSV_DescriptionAndLinkBehavior(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dl_q@test.com", "pass1234", false)
	handler := app.routes()

	qid := seedQuote(t, store, u.ID, "OpisLinkQuote", []model.DBRecord{
		{
			Name:        "Macierz NAS",
			Value:       "8000.00",
			Quantity:    1,
			Markup:      "5.00",
			Gwarancja:   "36 mies.",
			Description: "8-zatokowa macierz z kontrolerem 10GbE\nW zestawie szyny montażowe",
			Link:        "https://hurtownia-tajna.example/nas-99",
			Comments:    "TAJNY_KOMENTARZ",
		},
	})

	for _, path := range []string{"/print-quote?id=", "/print-quote-alt?id="} {
		req := httptest.NewRequest(http.MethodGet, path+strconv.FormatInt(qid, 10), nil)
		attachSession(req, app, u)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d", path, w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, "8-zatokowa macierz z kontrolerem 10GbE<br>W zestawie szyny montażowe") {
			t.Errorf("GET %s missing formatted item description", path)
		}
		if strings.Contains(body, "hurtownia-tajna.example") || strings.Contains(body, "TAJNY_KOMENTARZ") {
			t.Errorf("GET %s leaked internal link or comment", path)
		}
	}

	reqCSV := httptest.NewRequest(http.MethodGet, "/export-quotes-csv", nil)
	attachSession(reqCSV, app, u)
	wCSV := httptest.NewRecorder()
	handler.ServeHTTP(wCSV, reqCSV)
	if wCSV.Code != http.StatusOK {
		t.Fatalf("CSV status=%d", wCSV.Code)
	}
	rows, err := csv.NewReader(strings.NewReader(wCSV.Body.String())).ReadAll()
	if err != nil || len(rows) < 2 {
		t.Fatalf("CSV parse failed: len=%d err=%v", len(rows), err)
	}
	headerLine := strings.Join(rows[0], "|")
	dataLine := strings.Join(rows[1], "|")
	if !strings.Contains(headerLine, "Opis") || !strings.Contains(headerLine, "Link źródłowy") {
		t.Errorf("CSV header missing Opis/Link źródłowy: %q", headerLine)
	}
	if !strings.Contains(dataLine, "8-zatokowa macierz") || !strings.Contains(dataLine, "https://hurtownia-tajna.example/nas-99") {
		t.Errorf("CSV data missing description or link: %q", dataLine)
	}
}

func TestQuoteActionsMarkup(t *testing.T) {
	app, store := newTestServer(t)
	owner := seedUser(t, store, "actions-owner@test.com", "pass", false)
	viewer := seedUser(t, store, "actions-viewer@test.com", "pass", false)
	handler := app.routes()

	qid := seedQuote(t, store, owner.ID, "Compact Actions Quote", []model.DBRecord{
		{Name: "Laptop", Value: "5000.00", Quantity: 1, Markup: "10.00"},
	})
	if _, err := store.ShareQuote(context.Background(), int(qid), owner.ID, viewer.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote: %v", err)
	}
	qidStr := strconv.FormatInt(qid, 10)

	cases := []struct {
		name      string
		user      *model.User
		path      string
		want      []string
		forbidden []string
	}{
		{
			name: "dashboard owned",
			user: owner,
			path: "/",
			want: []string{
				"quote-table-wrapper",
				`role="region"`,
				`tabindex="0"`,
				`command="toggle-popover"`,
				`popover="auto"`,
				`focusgroup="menu nomemory"`,
				`action="/load-quote"`,
				`/pdf-quote?id=` + qidStr,
				`/export-quote-excel?id=` + qidStr,
				`/share-quote?id=` + qidStr,
				`action="/duplicate-quote"`,
				`action="/delete-quote"`,
				`/quote-versions?id=` + qidStr,
			},
			forbidden: []string{
				`popovertarget=`,
				`popovertargetaction=`,
				`role="menu"`,
				`role="menuitem"`,
			},
		},
		{
			name: "quotes owned",
			user: owner,
			path: "/quotes",
			want: []string{
				"quote-table-wrapper",
				`role="region"`,
				`tabindex="0"`,
				`command="toggle-popover"`,
				`popover="auto"`,
				`focusgroup="menu nomemory"`,
				`command="--sort"`,
				`action="/load-quote"`,
				`/pdf-quote?id=` + qidStr,
				`/export-quote-excel?id=` + qidStr,
				`/share-quote?id=` + qidStr,
				`action="/duplicate-quote"`,
				`action="/delete-quote"`,
				`/quote-versions?id=` + qidStr,
				"Udostępniona (1)",
			},
			forbidden: []string{
				`popovertarget=`,
				`popovertargetaction=`,
				`role="menu"`,
				`role="menuitem"`,
			},
		},
		{
			name: "quotes shared view-only",
			user: viewer,
			path: "/quotes?scope=shared",
			want: []string{
				"quote-table-wrapper",
				`role="region"`,
				`tabindex="0"`,
				`command="toggle-popover"`,
				`popover="auto"`,
				`focusgroup="menu nomemory"`,
				`/pdf-quote?id=` + qidStr,
				`/export-quote-excel?id=` + qidStr,
				`action="/duplicate-quote"`,
				`action="/leave-shared-quote"`,
				`/quote-versions?id=` + qidStr,
			},
			forbidden: []string{
				`popovertarget=`,
				`popovertargetaction=`,
				`role="menu"`,
				`role="menuitem"`,
				`action="/load-quote"`,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			attachSession(req, app, tc.user)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200", tc.path, w.Code)
			}
			body := w.Body.String()
			for _, sub := range tc.want {
				if !strings.Contains(body, sub) {
					t.Errorf("GET %s missing %q", tc.path, sub)
				}
			}
			for _, bad := range tc.forbidden {
				if strings.Contains(body, bad) {
					t.Errorf("GET %s unexpectedly contains %q", tc.path, bad)
				}
			}
		})
	}
}
