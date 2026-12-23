package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
	storePkg "github.com/medpd/quote-generator/internal/store"
)

func TestAddHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "add@test.com", "pass", false)
	handler := app.routes()

	form := strings.NewReader("name=Widget&value_net=100&quantity=2&markup=10&comments=note&gwarancja=1+rok")
	req := httptest.NewRequest(http.MethodPost, "/add", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}

	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Name != "Widget" {
		t.Errorf("Name = %q, want Widget", records[0].Name)
	}
}

func TestAddHandler_EmptyName(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "add2@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader("name=&value_net=100&quantity=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}
	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 0 {
		t.Error("no record should be created with empty name")
	}
}

func TestAddHandler_GET_Redirects(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "add3@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/add", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect for GET", w.Code)
	}
}

func TestUpdateHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "upd@test.com", "pass", false)
	id := seedRecord(t, store, u.ID, "Old", "50", 1, "0")
	handler := app.routes()

	form := "id=" + strconv.Itoa(int(id)) + "&name=Updated&value_net=200&quantity=3&markup=5&comments=new&gwarancja=2+lata"
	req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	rec, _ := store.GetByID(context.Background(), int(id), u.ID)
	if rec.Name != "Updated" {
		t.Errorf("Name = %q, want Updated", rec.Name)
	}
}

func TestDeleteHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "del@test.com", "pass", false)
	id := seedRecord(t, store, u.ID, "Delete Me", "10", 1, "0")
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/delete", strings.NewReader("id="+strconv.Itoa(int(id))))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	_, err := store.GetByID(context.Background(), int(id), u.ID)
	if err == nil {
		t.Error("record should be deleted")
	}
}

func TestClearDraftHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "clear@test.com", "pass", false)
	handler := app.routes()

	seedRecord(t, store, u.ID, "A", "10", 1, "0")
	seedRecord(t, store, u.ID, "B", "20", 1, "0")

	req := httptest.NewRequest(http.MethodPost, "/clear-draft", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 0 {
		t.Errorf("expected 0 records after clear, got %d", len(records))
	}
}

func TestClearDraftHandler_GET_Redirects(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "clear_get@test.com", "pass", false)
	handler := app.routes()

	seedRecord(t, store, u.ID, "Keep", "10", 1, "0")

	req := httptest.NewRequest(http.MethodGet, "/clear-draft", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want %d", w.Code, http.StatusSeeOther)
	}
	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 1 {
		t.Errorf("GET /clear-draft must not delete draft records, got %d", len(records))
	}
}

func TestEditHandler_Get_Redirects(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "edit@test.com", "pass", false)
	id := seedRecord(t, store, u.ID, "Editable", "10", 1, "0")
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/edit?id="+strconv.Itoa(int(id)), nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}
	loc := w.Header().Get("Location")
	if !strings.Contains(loc, "edit="+strconv.Itoa(int(id))) {
		t.Errorf("Location = %q, should contain edit ID", loc)
	}
}

func TestEditHandler_POST_Redirects(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "edit2@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodPost, "/edit", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect for POST", w.Code)
	}
}

func TestIndexHandler_Authenticated(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "idx@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/new", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDashboardHandler_Empty(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dash@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestDashboardHandler_NotFoundUnknownPath(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dash404@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/does-not-exist", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestDashboardHandler_DraftTotalIsNet(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dashnet@test.com", "pass", false)
	handler := app.routes()

	// Net = 100 * 1.10 * 2 = 220.00 (Gross would be 270.60)
	seedRecord(t, store, u.ID, "Item", "100.00", 2, "10.00")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	body := w.Body.String()
	if !strings.Contains(body, "220,00\u00a0PLN") {
		t.Errorf("dashboard should show draft net total 220,00 PLN")
	}
	if strings.Contains(body, "270,60\u00a0PLN") {
		t.Errorf("dashboard should not show gross total 270,60 PLN under Suma netto")
	}
}

func newWonTestQuote(userID int, name, client, quoteNumber string, total, totalVAT, totalMarkup float64) storePkg.QuoteSaveInput {
	return storePkg.QuoteSaveInput{
		UserID:      userID,
		Name:        name,
		Client:      model.ClientSnapshot{CompanyName: client},
		QuoteNumber: quoteNumber,
		VATRate:     model.DefaultVATRate,
		TotalValue:  total,
		TotalVAT:    totalVAT,
		TotalMarkup: totalMarkup,
	}
}

func TestDashboardHandler_SummaryCountsWonQuotesOnly(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dashwon@test.com", "pass", false)
	handler := app.routes()
	ctx := context.Background()

	// Seed active quote (must be excluded from financial summary).
	if _, err := store.CreateQuoteTx(ctx, newWonTestQuote(u.ID, "Active Quote", "Client A", "Q-ACT-1", 1000.00, 1230.00, 100.00)); err != nil {
		t.Fatalf("create active quote: %v", err)
	}

	// Seed archived quote (must be excluded from financial summary).
	archID, err := store.CreateQuoteTx(ctx, newWonTestQuote(u.ID, "Archived Quote", "Client B", "Q-ARC-1", 2000.00, 2460.00, 200.00))
	if err != nil {
		t.Fatalf("create archived quote: %v", err)
	}
	if err := store.UpdateQuoteStatus(ctx, int(archID), u.ID, model.QuoteStatusArchived); err != nil {
		t.Fatalf("archive quote: %v", err)
	}

	// Seed two won quotes (must be included in financial summary).
	won1ID, err := store.CreateQuoteTx(ctx, newWonTestQuote(u.ID, "Won Quote 1", "Client C", "Q-WON-1", 300.00, 369.00, 30.00))
	if err != nil {
		t.Fatalf("create won quote 1: %v", err)
	}
	if err := store.UpdateQuoteStatus(ctx, int(won1ID), u.ID, model.QuoteStatusWon); err != nil {
		t.Fatalf("mark quote 1 won: %v", err)
	}

	won2ID, err := store.CreateQuoteTx(ctx, newWonTestQuote(u.ID, "Won Quote 2", "Client D", "Q-WON-2", 500.00, 615.00, 50.00))
	if err != nil {
		t.Fatalf("create won quote 2: %v", err)
	}
	if err := store.UpdateQuoteStatus(ctx, int(won2ID), u.ID, model.QuoteStatusWon); err != nil {
		t.Fatalf("mark quote 2 won: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	body := w.Body.String()
	// Won totals: net = 800.00, gross = 984.00, avg = 400.00, markup = 80.00.
	for _, want := range []string{"800,00", "984,00", "400,00", "80,00"} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard should contain won-only KPI %q", want)
		}
	}
	// Combined totals (including active/archived) must not appear: net = 3800, gross = 4674, avg = 950, markup = 380.
	for _, unwanted := range []string{"3\u00a0800,00", "4\u00a0674,00", "950,00", "380,00"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("dashboard should not contain all-status KPI %q", unwanted)
		}
	}
}

func TestDashboardHandler_NoWonQuotesZeroSummary(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dashnowon@test.com", "pass", false)
	handler := app.routes()
	ctx := context.Background()

	if _, err := store.CreateQuoteTx(ctx, newWonTestQuote(u.ID, "Active Only", "Client A", "Q-ACT-1", 1000.00, 1230.00, 100.00)); err != nil {
		t.Fatalf("create active quote: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	body := w.Body.String()
	// Check that KPI cards show 0,00 (4 cards: net revenue, gross revenue, avg value, markup earned).
	if got := strings.Count(body, "0,00"); got < 4 {
		t.Errorf("expected at least 4 zero KPI values when no quotes are won, got %d", got)
	}
}

func TestEditHandler_RejectsInjectedID(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "editinj@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/edit?id=1%26error=Fake", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	loc := w.Header().Get("Location")
	if strings.Contains(loc, "Fake") {
		t.Errorf("editHandler allowed parameter injection in Location: %q", loc)
	}
}

func TestUpdateHandler_ValidationErrorPreservesEditQuery(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "updv@test.com", "pass", false)
	id := seedRecord(t, store, u.ID, "Old", "50", 1, "0")
	handler := app.routes()

	form := "id=" + strconv.Itoa(int(id)) + "&name=&value_net=200&quantity=1"
	req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	loc := w.Header().Get("Location")
	wantPrefix := "/new?edit=" + strconv.Itoa(int(id)) + "&error="
	if !strings.HasPrefix(loc, wantPrefix) {
		t.Errorf("Location = %q, want prefix %q", loc, wantPrefix)
	}
}

func TestReorderHandler_SuccessAndValidation(t *testing.T) {
	app, store := newTestServer(t)
	u1 := seedUser(t, store, "reord1@test.com", "pass", false)
	u2 := seedUser(t, store, "reord2@test.com", "pass", false)
	handler := app.routes()

	id1 := int(seedRecord(t, store, u1.ID, "Alpha", "10", 1, "0"))
	id2 := int(seedRecord(t, store, u1.ID, "Beta", "20", 1, "0"))
	id3 := int(seedRecord(t, store, u1.ID, "Gamma", "30", 1, "0"))
	otherID := int(seedRecord(t, store, u2.ID, "Foreign", "40", 1, "0"))

	t.Run("POST reorders records", func(t *testing.T) {
		body := `{"ids":[` + strconv.Itoa(id3) + `,` + strconv.Itoa(id1) + `,` + strconv.Itoa(id2) + `]}`
		req := httptest.NewRequest(http.MethodPost, "/reorder", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		attachSession(req, app, u1)

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusOK, w.Body.String())
		}

		records, _ := store.GetAll(context.Background(), u1.ID)
		if len(records) != 3 || records[0].Name != "Gamma" || records[1].Name != "Alpha" || records[2].Name != "Beta" {
			t.Errorf("unexpected order after reorder: %+v", records)
		}
	})

	t.Run("GET returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/reorder", nil)
		attachSession(req, app, u1)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("invalid JSON returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/reorder", strings.NewReader("{bad"))
		attachSession(req, app, u1)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
		}
	})

	t.Run("cross-user record ID returns 400", func(t *testing.T) {
		body := `{"ids":[` + strconv.Itoa(id1) + `,` + strconv.Itoa(otherID) + `]}`
		req := httptest.NewRequest(http.MethodPost, "/reorder", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		attachSession(req, app, u1)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
		}
	})
}

func TestSaveAndLoadQuotePreservesReorderedItems(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "reord_q@test.com", "pass", false)
	handler := app.routes()

	id1 := int(seedRecord(t, store, u.ID, "Item 1", "10", 1, "0"))
	id2 := int(seedRecord(t, store, u.ID, "Item 2", "20", 1, "0"))
	id3 := int(seedRecord(t, store, u.ID, "Item 3", "30", 1, "0"))

	if err := store.Reorder(context.Background(), u.ID, []int{id2, id3, id1}); err != nil {
		t.Fatalf("Reorder: %v", err)
	}

	// Save reordered draft as quote
	saveReq := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=Ordered+Quote"))
	saveReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(saveReq, app, u)
	saveW := httptest.NewRecorder()
	handler.ServeHTTP(saveW, saveReq)
	if saveW.Code != http.StatusSeeOther {
		t.Fatalf("save status = %d, want %d", saveW.Code, http.StatusSeeOther)
	}

	quotes, _ := store.GetAllQuotes(context.Background(), u.ID)
	if len(quotes) != 1 {
		t.Fatalf("expected 1 saved quote, got %d", len(quotes))
	}
	items, _ := store.GetQuoteItems(context.Background(), quotes[0].ID, u.ID)
	if len(items) != 3 || items[0].Name != "Item 2" || items[1].Name != "Item 3" || items[2].Name != "Item 1" {
		t.Fatalf("saved quote items did not preserve order: %+v", items)
	}

	// Load quote back into draft and verify order is preserved
	loadReq := httptest.NewRequest(http.MethodPost, "/load-quote", strings.NewReader("quote_id="+strconv.Itoa(quotes[0].ID)))
	loadReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(loadReq, app, u)
	loadW := httptest.NewRecorder()
	handler.ServeHTTP(loadW, loadReq)
	if loadW.Code != http.StatusSeeOther {
		t.Fatalf("load status = %d, want %d", loadW.Code, http.StatusSeeOther)
	}

	draft, _ := store.GetAll(context.Background(), u.ID)
	if len(draft) != 3 || draft[0].Name != "Item 2" || draft[1].Name != "Item 3" || draft[2].Name != "Item 1" {
		t.Fatalf("reloaded draft did not preserve order: %+v", draft)
	}
}

func TestDraftVATHandler_AndGrossCalculation(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dvat@test.com", "pass", false)
	handler := app.routes()

	// Set draft VAT to 8%
	req := httptest.NewRequest(http.MethodPost, "/draft-vat", strings.NewReader("vat_rate=8"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/new" {
		t.Fatalf("POST /draft-vat got status=%d loc=%q, want 303 /new", w.Code, w.Header().Get("Location"))
	}

	// Add record by gross value 108.00 -> must compute net 100.00 at 8% VAT
	addReq := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader("name=Medical+Service&value_gross=108.00&quantity=1&markup=0"))
	addReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(addReq, app, u)
	addW := httptest.NewRecorder()
	handler.ServeHTTP(addW, addReq)
	if addW.Code != http.StatusSeeOther {
		t.Fatalf("POST /add status = %d, want 303", addW.Code)
	}

	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 1 || records[0].Value != "100.00" {
		t.Fatalf("expected stored net value 100.00 using 8%% draft VAT, got %+v", records)
	}

	// Set draft VAT to 0% (must not fall back to 23%)
	req0 := httptest.NewRequest(http.MethodPost, "/draft-vat", strings.NewReader("vat_rate=0"))
	req0.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req0, app, u)
	w0 := httptest.NewRecorder()
	handler.ServeHTTP(w0, req0)
	if w0.Code != http.StatusSeeOther {
		t.Fatalf("POST /draft-vat 0%% status = %d, want 303", w0.Code)
	}
	if got := app.activeDraftVATRate(context.Background(), u.ID); !approxEqual(got, 0) {
		t.Errorf("activeDraftVATRate = %v, want 0", got)
	}

	// Preserve edit_id query param when switching VAT during item edit
	reqEdit := httptest.NewRequest(http.MethodPost, "/draft-vat", strings.NewReader("vat_rate=5&edit_id="+strconv.Itoa(records[0].ID)))
	reqEdit.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqEdit, app, u)
	wEdit := httptest.NewRecorder()
	handler.ServeHTTP(wEdit, reqEdit)
	wantLoc := "/new?edit=" + strconv.Itoa(records[0].ID)
	if wEdit.Header().Get("Location") != wantLoc {
		t.Errorf("Location = %q, want %q", wEdit.Header().Get("Location"), wantLoc)
	}

	// Invalid VAT rate redirects with error
	reqBad := httptest.NewRequest(http.MethodPost, "/draft-vat", strings.NewReader("vat_rate=-5"))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqBad, app, u)
	wBad := httptest.NewRecorder()
	handler.ServeHTTP(wBad, reqBad)
	if !strings.Contains(wBad.Header().Get("Location"), "error=") {
		t.Errorf("expected error redirect for invalid VAT, got %q", wBad.Header().Get("Location"))
	}
}

func TestUpdateHandler_GrossSourceOverridesStaleNet(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "updgross@test.com", "pass", false)
	handler := app.routes()

	if err := store.SetDraftVATRate(context.Background(), u.ID, 8); err != nil {
		t.Fatalf("SetDraftVATRate: %v", err)
	}
	id := seedRecord(t, store, u.ID, "Item", "100.00", 1, "0.00")

	// Simulate fast submit after editing gross field while net still holds stale 100.00
	form := "id=" + strconv.Itoa(int(id)) + "&name=Item&value_net=100.00&value_gross=216.00&value_source=gross&quantity=1&markup=0"
	req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/new" {
		t.Fatalf("POST /update got status=%d loc=%q, want 303 /new", w.Code, w.Header().Get("Location"))
	}

	rec, err := store.GetByID(context.Background(), int(id), u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if rec.Value != "200.00" {
		t.Errorf("stored Value = %q, want 200.00", rec.Value)
	}

	// Sub-grosz gross value must be rejected rather than stored as 0.00
	addReq := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader("name=Tiny&value_gross=0.004&quantity=1&markup=0"))
	addReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(addReq, app, u)
	addW := httptest.NewRecorder()
	handler.ServeHTTP(addW, addReq)
	if !strings.Contains(addW.Header().Get("Location"), "error=") {
		t.Errorf("expected error redirect for sub-grosz value, got %q", addW.Header().Get("Location"))
	}
	records, _ := store.GetAll(context.Background(), u.ID)
	if len(records) != 1 {
		t.Errorf("expected sub-grosz record not to be stored, got %d records", len(records))
	}
}

func TestIndexHandler_DraftTableUnitGrossExcludesMarkup(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "tblgross@test.com", "pass", false)
	handler := app.routes()

	// Base net 100.00, 10% markup, qty 2, 23% VAT:
	// Unit base gross = 123.00 (WITHOUT markup); unit gross WITH markup would be 135.30.
	// Line total with markup + VAT = 270.60.
	seedRecord(t, store, u.ID, "Server", "100.00", 2, "10.00")

	req := httptest.NewRequest(http.MethodGet, "/new", nil)
	attachSession(req, app, u)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GET /new status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, ">123,00<") {
		t.Errorf("draft table should display base unit gross 123,00 matching base unit net 100,00")
	}
	if strings.Contains(body, ">135,30<") {
		t.Errorf("draft table unit gross column should not include markup (found 135,30)")
	}
	if !strings.Contains(body, `name="value_source"`) || !strings.Contains(body, "const vatBps") {
		t.Errorf("/new page missing value_source tracking or integer vatBps calculator")
	}
	if !strings.Contains(body, `type="text" inputmode="decimal" autocomplete="off" id="value-net-add" name="value_net"`) {
		t.Errorf("/new add form should use text input with decimal inputmode for value_net")
	}
	if !strings.Contains(body, `type="text" inputmode="decimal" autocomplete="off" id="value-gross-add" name="value_gross"`) {
		t.Errorf("/new add form should use text input with decimal inputmode for value_gross")
	}
}

func TestAddAndUpdateHandler_FormattedPrices(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "fmtprice@test.com", "pass", false)
	handler := app.routes()

	// Add with "120zł"
	addForm1 := url.Values{
		"name":      {"Kabel HDMI"},
		"value_net": {"120zł"},
		"quantity":  {"1"},
		"markup":    {"0"},
	}
	req1 := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader(addForm1.Encode()))
	req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req1, app, u)
	w1 := httptest.NewRecorder()
	handler.ServeHTTP(w1, req1)
	if w1.Code != http.StatusSeeOther || w1.Header().Get("Location") != "/new" {
		t.Fatalf("POST /add 120zł got status=%d loc=%q, want 303 /new", w1.Code, w1.Header().Get("Location"))
	}

	// Add with "1 1120,20 zł"
	addForm2 := url.Values{
		"name":      {"Serwer"},
		"value_net": {"1 1120,20 zł"},
		"quantity":  {"2"},
		"markup":    {"0"},
	}
	req2 := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader(addForm2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req2, app, u)
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	if w2.Code != http.StatusSeeOther || w2.Header().Get("Location") != "/new" {
		t.Fatalf("POST /add '1 1120,20 zł' got status=%d loc=%q, want 303 /new", w2.Code, w2.Header().Get("Location"))
	}

	records, err := store.GetAll(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}
	if records[0].Value != "120.00" {
		t.Errorf("records[0].Value = %q, want 120.00", records[0].Value)
	}
	if records[1].Value != "11120.20" {
		t.Errorf("records[1].Value = %q, want 11120.20", records[1].Value)
	}

	// Update via gross with spaces and currency ("1 230,00 zł" at 23% VAT -> 1000.00 net)
	updForm := url.Values{
		"id":           {strconv.Itoa(records[0].ID)},
		"name":         {"Kabel HDMI Pro"},
		"value_net":    {"120.00"},
		"value_gross":  {"1 230,00 zł"},
		"value_source": {"gross"},
		"quantity":     {"1"},
		"markup":       {"0"},
	}
	reqUpd := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(updForm.Encode()))
	reqUpd.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqUpd, app, u)
	wUpd := httptest.NewRecorder()
	handler.ServeHTTP(wUpd, reqUpd)
	if wUpd.Code != http.StatusSeeOther || wUpd.Header().Get("Location") != "/new" {
		t.Fatalf("POST /update formatted gross got status=%d loc=%q, want 303 /new", wUpd.Code, wUpd.Header().Get("Location"))
	}

	updated, err := store.GetByID(context.Background(), records[0].ID, u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if updated.Value != "1000.00" {
		t.Errorf("updated.Value = %q, want 1000.00", updated.Value)
	}

	// Verify edit form also uses text input with decimal inputmode
	reqEdit := httptest.NewRequest(http.MethodGet, "/new?edit="+strconv.Itoa(records[0].ID), nil)
	attachSession(reqEdit, app, u)
	wEdit := httptest.NewRecorder()
	handler.ServeHTTP(wEdit, reqEdit)
	editBody := wEdit.Body.String()
	if !strings.Contains(editBody, `type="text" inputmode="decimal" autocomplete="off" id="value-net-edit" name="value_net"`) {
		t.Errorf("/new edit form should use text input with decimal inputmode for value_net")
	}
	if !strings.Contains(editBody, `type="text" inputmode="decimal" autocomplete="off" id="value-gross-edit" name="value_gross"`) {
		t.Errorf("/new edit form should use text input with decimal inputmode for value_gross")
	}
}

func TestAddAndUpdateHandlers_DescriptionAndLink(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "dl_srv@test.com", "pass1234", false)
	handler := app.routes()

	// Reject javascript: URL on /add
	badForm := url.Values{
		"name":        {"Evil"},
		"value_net":   {"100"},
		"quantity":    {"1"},
		"description": {"Opis"},
		"link":        {"javascript:alert(1)"},
	}
	reqBad := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader(badForm.Encode()))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqBad, app, u)
	wBad := httptest.NewRecorder()
	handler.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusSeeOther || !strings.HasPrefix(wBad.Header().Get("Location"), "/new?error=") {
		t.Fatalf("expected error redirect for javascript link, got %d %q", wBad.Code, wBad.Header().Get("Location"))
	}
	if recs, _ := store.GetAll(context.Background(), u.ID); len(recs) != 0 {
		t.Fatalf("record should not be created with invalid link")
	}

	// Add with bare domain link (normalized to https://) and multi-line description
	okForm := url.Values{
		"name":        {"Serwer 2U"},
		"value_net":   {"5000"},
		"quantity":    {"1"},
		"markup":      {"10"},
		"description": {"2x Xeon Silver\r\n64 GB RAM"},
		"link":        {"www.x-kom.pl/p/12345-serwer.html"},
		"comments":    {"Dystrybutor ABC"},
	}
	reqOK := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader(okForm.Encode()))
	reqOK.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqOK, app, u)
	wOK := httptest.NewRecorder()
	handler.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusSeeOther || wOK.Header().Get("Location") != "/new" {
		t.Fatalf("POST /add got %d %q, want 303 /new", wOK.Code, wOK.Header().Get("Location"))
	}

	recs, err := store.GetAll(context.Background(), u.ID)
	if err != nil || len(recs) != 1 {
		t.Fatalf("GetAll: len=%d err=%v", len(recs), err)
	}
	if recs[0].Description != "2x Xeon Silver\n64 GB RAM" || recs[0].Link != "https://www.x-kom.pl/p/12345-serwer.html" {
		t.Fatalf("unexpected persisted record: %+v", recs[0])
	}

	// Verify /new renders clickable safe link and description
	reqIdx := httptest.NewRequest(http.MethodGet, "/new", nil)
	attachSession(reqIdx, app, u)
	wIdx := httptest.NewRecorder()
	handler.ServeHTTP(wIdx, reqIdx)
	body := wIdx.Body.String()
	if !strings.Contains(body, `href="https://www.x-kom.pl/p/12345-serwer.html" target="_blank" rel="noopener noreferrer"`) {
		t.Errorf("/new missing clickable safe link pill")
	}
	if !strings.Contains(body, "x-kom.pl/p/12345-serwer.html") || !strings.Contains(body, "2x Xeon Silver") {
		t.Errorf("/new missing link label or description")
	}

	// Reject invalid link on /update
	badUpd := url.Values{
		"id":        {strconv.Itoa(recs[0].ID)},
		"name":      {"Serwer 2U"},
		"value_net": {"5000"},
		"quantity":  {"1"},
		"link":      {"data:text/html,boom"},
	}
	reqBadUpd := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(badUpd.Encode()))
	reqBadUpd.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqBadUpd, app, u)
	wBadUpd := httptest.NewRecorder()
	handler.ServeHTTP(wBadUpd, reqBadUpd)
	if wBadUpd.Code != http.StatusSeeOther || !strings.Contains(wBadUpd.Header().Get("Location"), "error=") {
		t.Fatalf("expected error redirect on /update invalid link, got %d %q", wBadUpd.Code, wBadUpd.Header().Get("Location"))
	}

	// Update description and link cleanly
	okUpd := url.Values{
		"id":          {strconv.Itoa(recs[0].ID)},
		"name":        {"Serwer 2U v2"},
		"value_net":   {"5100"},
		"quantity":    {"1"},
		"description": {"Zaktualizowany opis"},
		"link":        {"morele.net/serwer-99"},
	}
	reqUpd := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(okUpd.Encode()))
	reqUpd.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqUpd, app, u)
	wUpd := httptest.NewRecorder()
	handler.ServeHTTP(wUpd, reqUpd)
	if wUpd.Code != http.StatusSeeOther || wUpd.Header().Get("Location") != "/new" {
		t.Fatalf("POST /update got %d %q, want 303 /new", wUpd.Code, wUpd.Header().Get("Location"))
	}

	updated, _ := store.GetByID(context.Background(), recs[0].ID, u.ID)
	if updated.Description != "Zaktualizowany opis" || updated.Link != "https://morele.net/serwer-99" {
		t.Errorf("unexpected updated record: %+v", updated)
	}
}
