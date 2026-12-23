package server

import (
	"context"
	"encoding/csv"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medpd/quote-generator/internal/model"
	storePkg "github.com/medpd/quote-generator/internal/store"
)

func TestClientsHandlers_CRUDAndSearch(t *testing.T) {
	app, store := newTestServer(t)
	u1 := seedUser(t, store, "cl1@test.com", "pass", false)
	u2 := seedUser(t, store, "cl2@test.com", "pass", false)
	handler := app.routes()
	ctx := context.Background()

	// Create validation failure (empty company name)
	formEmpty := url.Values{"company_name": {"   "}}
	reqEmpty := httptest.NewRequest(http.MethodPost, "/clients/create", strings.NewReader(formEmpty.Encode()))
	reqEmpty.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqEmpty, app, u1)
	wEmpty := httptest.NewRecorder()
	handler.ServeHTTP(wEmpty, reqEmpty)
	if wEmpty.Code != http.StatusSeeOther || !strings.Contains(wEmpty.Header().Get("Location"), "error=") {
		t.Fatalf("empty name create: status=%d loc=%q", wEmpty.Code, wEmpty.Header().Get("Location"))
	}

	// Create valid client
	formCreate := url.Values{
		"company_name": {"MedTech Sp. z o.o."},
		"vat_id":       {"PL5251234567"},
		"address":      {"ul. Marszałkowska 1\n00-001 Warszawa"},
		"contact_name": {"Marek Nowak"},
		"email":        {"marek@medtech.pl"},
		"phone":        {"+48 22 000 11 22"},
		"notes":        {"PRIVATE INTERNAL NOTE"},
	}
	reqCreate := httptest.NewRequest(http.MethodPost, "/clients/create", strings.NewReader(formCreate.Encode()))
	reqCreate.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqCreate, app, u1)
	wCreate := httptest.NewRecorder()
	handler.ServeHTTP(wCreate, reqCreate)
	if wCreate.Code != http.StatusSeeOther || !strings.Contains(wCreate.Header().Get("Location"), "message=") {
		t.Fatalf("create: status=%d loc=%q", wCreate.Code, wCreate.Header().Get("Location"))
	}

	clients, err := store.ListClients(ctx, u1.ID, "")
	if err != nil || len(clients) != 1 {
		t.Fatalf("ListClients: %+v err=%v", clients, err)
	}
	cid := clients[0].ID

	// GET /clients search hit and miss
	reqList := httptest.NewRequest(http.MethodGet, "/clients?q=525123", nil)
	attachSession(reqList, app, u1)
	wList := httptest.NewRecorder()
	handler.ServeHTTP(wList, reqList)
	if wList.Code != http.StatusOK || !strings.Contains(wList.Body.String(), "MedTech Sp. z o.o.") || !strings.Contains(wList.Body.String(), "PRIVATE INTERNAL NOTE") {
		t.Errorf("GET /clients search hit failed: status=%d", wList.Code)
	}

	reqMiss := httptest.NewRequest(http.MethodGet, "/clients?q=nonexistent", nil)
	attachSession(reqMiss, app, u1)
	wMiss := httptest.NewRecorder()
	handler.ServeHTTP(wMiss, reqMiss)
	if wMiss.Code != http.StatusOK || strings.Contains(wMiss.Body.String(), "MedTech Sp. z o.o.") {
		t.Errorf("GET /clients search miss should exclude MedTech")
	}

	// Cross-user cannot edit or delete u1's client
	formHijack := url.Values{"client_id": {strconv.Itoa(cid)}, "company_name": {"Hacked"}}
	reqHijack := httptest.NewRequest(http.MethodPost, "/clients/update", strings.NewReader(formHijack.Encode()))
	reqHijack.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqHijack, app, u2)
	wHijack := httptest.NewRecorder()
	handler.ServeHTTP(wHijack, reqHijack)
	if !strings.Contains(wHijack.Header().Get("Location"), "error=") {
		t.Errorf("cross-user update should redirect with error, got %q", wHijack.Header().Get("Location"))
	}

	// Start quote pre-fills draft_meta
	reqStart := httptest.NewRequest(http.MethodPost, "/clients/start-quote", strings.NewReader(url.Values{"client_id": {strconv.Itoa(cid)}}.Encode()))
	reqStart.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqStart, app, u1)
	wStart := httptest.NewRecorder()
	handler.ServeHTTP(wStart, reqStart)
	if wStart.Code != http.StatusSeeOther || wStart.Header().Get("Location") != "/new" {
		t.Fatalf("start-quote: status=%d loc=%q", wStart.Code, wStart.Header().Get("Location"))
	}
	dm, err := store.GetDraftMeta(ctx, u1.ID)
	if err != nil || dm == nil || dm.ClientID == nil || *dm.ClientID != cid || dm.ClientVatID != "PL5251234567" {
		t.Fatalf("draft_meta after start-quote: %+v err=%v", dm, err)
	}

	// Save quote from draft with client_id only (progressive enhancement without JS)
	seedRecord(t, store, u1.ID, "Scanner", "1000.00", 1, "0.00")
	reqSave := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader(url.Values{
		"quote_name": {"Oferta MedTech"},
		"client_id":  {strconv.Itoa(cid)},
	}.Encode()))
	reqSave.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqSave, app, u1)
	wSave := httptest.NewRecorder()
	handler.ServeHTTP(wSave, reqSave)
	if wSave.Code != http.StatusSeeOther {
		t.Fatalf("save-quote: status=%d", wSave.Code)
	}

	quotes, _ := store.GetAllQuotes(ctx, u1.ID)
	if len(quotes) != 1 || quotes[0].ClientID == nil || *quotes[0].ClientID != cid || quotes[0].ClientCompanyName != "MedTech Sp. z o.o." || quotes[0].ClientVatID != "PL5251234567" {
		t.Fatalf("saved quote snapshot mismatch: %+v", quotes)
	}
	qid := quotes[0].ID

	// Print classic and modern HTML include client snapshot details and NEVER print internal notes.
	for _, path := range []string{"/print-quote?id=", "/print-quote-alt?id="} {
		reqP := httptest.NewRequest(http.MethodGet, path+strconv.Itoa(qid), nil)
		attachSession(reqP, app, u1)
		wP := httptest.NewRecorder()
		handler.ServeHTTP(wP, reqP)
		body := wP.Body.String()
		unescaped := html.UnescapeString(body)
		if wP.Code != http.StatusOK {
			t.Fatalf("%s status=%d", path, wP.Code)
		}
		for _, want := range []string{"MedTech Sp. z o.o.", "PL5251234567", "Marek Nowak", "marek@medtech.pl", "+48 22 000 11 22", "ul. Marszałkowska 1"} {
			if !strings.Contains(unescaped, want) {
				t.Errorf("%s missing %q", path, want)
			}
		}
		if strings.Contains(body, "PRIVATE INTERNAL NOTE") || strings.Contains(unescaped, "PRIVATE INTERNAL NOTE") {
			t.Errorf("%s leaked private internal notes", path)
		}
	}

	// PDF export succeeds and contains non-empty PDF header.
	reqPDF := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+strconv.Itoa(qid)+"&layout=modern", nil)
	attachSession(reqPDF, app, u1)
	wPDF := httptest.NewRecorder()
	handler.ServeHTTP(wPDF, reqPDF)
	if wPDF.Code != http.StatusOK || !strings.HasPrefix(wPDF.Body.String(), "%PDF-") {
		t.Fatalf("PDF export failed: status=%d len=%d", wPDF.Code, wPDF.Body.Len())
	}

	// CSV export appends the 5 client columns plus item description and link.
	reqCSV := httptest.NewRequest(http.MethodGet, "/export-quotes-csv", nil)
	attachSession(reqCSV, app, u1)
	wCSV := httptest.NewRecorder()
	handler.ServeHTTP(wCSV, reqCSV)
	rows, err := csv.NewReader(strings.NewReader(wCSV.Body.String())).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("CSV parse failed: rows=%d err=%v", len(rows), err)
	}
	if len(rows[0]) != 25 {
		t.Fatalf("CSV header cols = %d, want 25", len(rows[0]))
	}
	if rows[1][18] != "PL5251234567" || rows[1][20] != "Marek Nowak" || rows[1][21] != "marek@medtech.pl" || rows[1][22] != "'+48 22 000 11 22" {
		t.Errorf("CSV client snapshot cols mismatch: %v", rows[1][18:])
	}

	// Update client & verify quote list filter + delete preserving quote.
	formUpd := url.Values{"client_id": {strconv.Itoa(cid)}, "company_name": {"MedTech Updated"}}
	reqUpd := httptest.NewRequest(http.MethodPost, "/clients/update", strings.NewReader(formUpd.Encode()))
	reqUpd.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqUpd, app, u1)
	handler.ServeHTTP(httptest.NewRecorder(), reqUpd)

	// Delete client
	reqDel := httptest.NewRequest(http.MethodPost, "/clients/delete", strings.NewReader(url.Values{"client_id": {strconv.Itoa(cid)}}.Encode()))
	reqDel.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqDel, app, u1)
	wDel := httptest.NewRecorder()
	handler.ServeHTTP(wDel, reqDel)
	if wDel.Code != http.StatusSeeOther || !strings.Contains(wDel.Header().Get("Location"), "message=") {
		t.Fatalf("delete client: status=%d loc=%q", wDel.Code, wDel.Header().Get("Location"))
	}

	qAfter, err := store.GetQuote(ctx, qid, u1.ID)
	if err != nil || qAfter.ClientID != nil || qAfter.ClientCompanyName != "MedTech Sp. z o.o." {
		t.Errorf("quote after client delete: %+v err=%v", qAfter, err)
	}
}

func TestSaveQuote_SaveToDirectoryCheckboxAndQuotesFilter(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "savedir@test.com", "pass", false)
	handler := app.routes()
	ctx := context.Background()

	seedRecord(t, store, u.ID, "Rack", "500.00", 1, "0.00")
	form := url.Values{
		"quote_name":          {"Dir Quote"},
		"client_company_name": {"Fresh Client"},
		"client_vat_id":       {"PL7778889990"},
		"save_client":         {"on"},
	}
	req := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("save-quote status=%d", w.Code)
	}

	clients, err := store.ListClients(ctx, u.ID, "")
	if err != nil || len(clients) != 1 || clients[0].CompanyName != "Fresh Client" || clients[0].VatID != "PL7778889990" {
		t.Fatalf("expected auto-saved client, got %+v err=%v", clients, err)
	}
	cid := clients[0].ID

	// Add another quote for a different unlinked client.
	if _, err := store.CreateQuoteTx(ctx, storePkg.QuoteSaveInput{
		UserID:      u.ID,
		Name:        "Other Quote",
		Client:      model.ClientSnapshot{CompanyName: "Other Co"},
		QuoteNumber: model.GenerateQuoteNumber(u.ID, time.UTC),
		VATRate:     23,
	}); err != nil {
		t.Fatalf("CreateQuoteTx other: %v", err)
	}

	reqFilter := httptest.NewRequest(http.MethodGet, "/quotes?client_id="+strconv.Itoa(cid), nil)
	attachSession(reqFilter, app, u)
	wFilter := httptest.NewRecorder()
	handler.ServeHTTP(wFilter, reqFilter)
	body := wFilter.Body.String()
	wantHref := `href="/quotes?client_id=` + strconv.Itoa(cid) + `"`
	if wFilter.Code != http.StatusOK || !strings.Contains(body, "Dir Quote") || strings.Contains(body, "Other Quote") || !strings.Contains(body, wantHref) {
		t.Errorf("/quotes?client_id filter mismatch (status=%d, hasHref=%v)", wFilter.Code, strings.Contains(body, wantHref))
	}
}

func TestImportLegacyClientsHandler(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "imph@test.com", "pass", false)
	handler := app.routes()
	ctx := context.Background()

	if _, err := store.CreateQuoteTx(ctx, storePkg.QuoteSaveInput{
		UserID:  u.ID,
		Name:    "Legacy Q1",
		Client:  model.ClientSnapshot{CompanyName: "Old Corp"},
		VATRate: 23,
	}); err != nil {
		t.Fatalf("seed legacy quote: %v", err)
	}

	reqBanner := httptest.NewRequest(http.MethodGet, "/clients", nil)
	attachSession(reqBanner, app, u)
	wBanner := httptest.NewRecorder()
	handler.ServeHTTP(wBanner, reqBanner)
	if !strings.Contains(wBanner.Body.String(), "/clients/import-legacy") {
		t.Fatalf("expected import banner on /clients")
	}

	reqImp := httptest.NewRequest(http.MethodPost, "/clients/import-legacy", nil)
	attachSession(reqImp, app, u)
	wImp := httptest.NewRecorder()
	handler.ServeHTTP(wImp, reqImp)
	if wImp.Code != http.StatusSeeOther || !strings.Contains(wImp.Header().Get("Location"), "message=") {
		t.Fatalf("import-legacy: status=%d loc=%q", wImp.Code, wImp.Header().Get("Location"))
	}

	clients, _ := store.ListClients(ctx, u.ID, "")
	if len(clients) != 1 || clients[0].CompanyName != "Old Corp" || clients[0].QuoteCount != 1 {
		t.Errorf("unexpected imported clients: %+v", clients)
	}
}
