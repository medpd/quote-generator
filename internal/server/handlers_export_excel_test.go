package server

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/medpd/quote-generator/internal/importer"
	"github.com/medpd/quote-generator/internal/model"
)

func TestExportQuoteExcelHandler_AuthAndIsolation(t *testing.T) {
	app, store := newTestServer(t)
	u1 := seedUser(t, store, "xlsx1@test.com", "pass1234", false)
	u2 := seedUser(t, store, "xlsx2@test.com", "pass1234", false)
	handler := app.routes()

	qid := strconv.FormatInt(seedQuote(t, store, u1.ID, "Secret Offer", []model.DBRecord{
		{Name: "Item A", Value: "100.00", Quantity: 1, Markup: "0.00"},
	}), 10)

	// Unauthenticated redirects to /login.
	reqAnon := httptest.NewRequest(http.MethodGet, "/export-quote-excel?id="+qid, nil)
	wAnon := httptest.NewRecorder()
	handler.ServeHTTP(wAnon, reqAnon)
	if wAnon.Code != http.StatusFound || wAnon.Header().Get("Location") != "/login" {
		t.Errorf("unauthenticated got status=%d loc=%q, want 302 /login", wAnon.Code, wAnon.Header().Get("Location"))
	}

	// Cross-user access returns 404.
	reqOther := httptest.NewRequest(http.MethodGet, "/export-quote-excel?id="+qid, nil)
	attachSession(reqOther, app, u2)
	wOther := httptest.NewRecorder()
	handler.ServeHTTP(wOther, reqOther)
	if wOther.Code != http.StatusNotFound {
		t.Errorf("cross-user got status=%d, want 404", wOther.Code)
	}

	// POST rejected with 405.
	reqPost := httptest.NewRequest(http.MethodPost, "/export-quote-excel?id="+qid, nil)
	attachSession(reqPost, app, u1)
	wPost := httptest.NewRecorder()
	handler.ServeHTTP(wPost, reqPost)
	if wPost.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST got status=%d, want 405", wPost.Code)
	}

	// HEAD returns 200 with headers and empty body.
	reqHead := httptest.NewRequest(http.MethodHead, "/export-quote-excel?id="+qid, nil)
	attachSession(reqHead, app, u1)
	wHead := httptest.NewRecorder()
	handler.ServeHTTP(wHead, reqHead)
	if wHead.Code != http.StatusOK {
		t.Errorf("HEAD got status=%d, want 200", wHead.Code)
	}
	if wHead.Body.Len() != 0 {
		t.Errorf("HEAD body length = %d, want 0", wHead.Body.Len())
	}
	if cl := wHead.Header().Get("Content-Length"); cl == "" || cl == "0" {
		t.Errorf("HEAD Content-Length = %q, want positive byte count", cl)
	}
}

func TestExportQuoteExcelHandler_ValidationErrors(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "xlsxval@test.com", "pass1234", false)
	handler := app.routes()

	qid := strconv.FormatInt(seedQuote(t, store, u.ID, "Valid Quote", []model.DBRecord{
		{Name: "Widget", Value: "50.00", Quantity: 1, Markup: "0.00"},
	}), 10)

	badQueries := []struct {
		name string
		path string
		want int
	}{
		{"invalid id", "/export-quote-excel?id=abc", http.StatusBadRequest},
		{"missing quote", "/export-quote-excel?id=99999", http.StatusNotFound},
		{"invalid version", "/export-quote-excel?id=" + qid + "&version=0", http.StatusBadRequest},
		{"missing version", "/export-quote-excel?id=" + qid + "&version=99", http.StatusNotFound},
		{"invalid lang", "/export-quote-excel?id=" + qid + "&lang=xx", http.StatusBadRequest},
	}

	for _, tc := range badQueries {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			attachSession(req, app, u)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Errorf("GET %s status = %d, want %d", tc.path, w.Code, tc.want)
			}
		})
	}
}

func TestExportQuoteExcelHandler_RoundTripViaImportPreview(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "xlsxrt@test.com", "pass1234", false)
	handler := app.routes()

	qid := strconv.FormatInt(seedQuote(t, store, u.ID, "RoundTrip Offer", []model.DBRecord{
		{
			Name:        "Macierz NAS",
			Description: "8 zatok\nKontroler 10GbE",
			Value:       "8500.25",
			Quantity:    2,
			Markup:      "10.50",
			Gwarancja:   "36 mies.",
			Link:        "https://www.x-kom.pl/p/nas",
			Comments:    "Wewnętrzna notatka",
		},
		{
			Name:     "Usługa wdrożenia",
			Value:    "1200.00",
			Quantity: 1,
			Markup:   "0.00",
		},
	}), 10)

	req := httptest.NewRequest(http.MethodGet, "/export-quote-excel?id="+qid, nil)
	attachSession(req, app, u)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /export-quote-excel status = %d, want 200", w.Code)
	}
	wantCT := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	if ct := w.Header().Get("Content-Type"); ct != wantCT {
		t.Errorf("Content-Type = %q, want %q", ct, wantCT)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", cc)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, `attachment; filename="Oferta_`) || !strings.Contains(cd, ".xlsx") {
		t.Errorf("Content-Disposition = %q", cd)
	}

	// Upload exported workbook straight to POST /import/preview.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "exported.xlsx")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(w.Body.Bytes())
	_ = mw.Close()

	prevReq := httptest.NewRequest(http.MethodPost, "/import/preview", &body)
	prevReq.Header.Set("Content-Type", mw.FormDataContentType())
	attachSession(prevReq, app, u)
	prevW := httptest.NewRecorder()
	handler.ServeHTTP(prevW, prevReq)
	if prevW.Code != http.StatusOK {
		t.Fatalf("POST /import/preview status = %d, body = %s", prevW.Code, prevW.Body.String())
	}

	var preview importer.WorkbookImportPreview
	if err := json.Unmarshal(prevW.Body.Bytes(), &preview); err != nil {
		t.Fatalf("decode preview JSON: %v", err)
	}
	if preview.DefaultSheet != "Oferta" || len(preview.Sheets) != 2 {
		t.Fatalf("unexpected preview sheets: default=%q len=%d", preview.DefaultSheet, len(preview.Sheets))
	}
	sp := preview.Sheets[0]
	if len(sp.Items) != 2 || len(sp.Skipped) != 0 {
		t.Fatalf("unexpected preview items/skipped: items=%+v skipped=%+v", sp.Items, sp.Skipped)
	}
	if sp.Items[0].Name != "Macierz NAS" || sp.Items[0].Description != "8 zatok\nKontroler 10GbE" ||
		!approxEqual(sp.Items[0].ValueNet, 8500.25) || sp.Items[0].Quantity != 2 ||
		!approxEqual(sp.Items[0].Markup, 10.50) || sp.Items[0].Gwarancja != "36 mies." ||
		sp.Items[0].Link != "https://www.x-kom.pl/p/nas" || sp.Items[0].Comments != "Wewnętrzna notatka" {
		t.Errorf("first imported item mismatch: %+v", sp.Items[0])
	}
	if sp.Items[1].Name != "Usługa wdrożenia" || !approxEqual(sp.Items[1].ValueNet, 1200.00) || sp.Items[1].Quantity != 1 {
		t.Errorf("second imported item mismatch: %+v", sp.Items[1])
	}
}

func TestExportQuoteExcelHandler_VersionsVATLangAndUI(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "xlsxopts@test.com", "pass1234", false)
	handler := app.routes()
	ctx := context.Background()

	_ = store.SetSetting(ctx, "your_company_name", "Firma Eksport Sp. z o.o.", u.ID)
	_ = store.SetSetting(ctx, "default_vat_rate", "8", u.ID)
	seedRecord(t, store, u.ID, "Pozycja VAT", "100.00", 1, "0.00")

	save1 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=VAT+XLSX&client_company_name=Klient+X"))
	save1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(save1, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), save1)

	quotes, _ := store.GetAllQuotes(ctx, u.ID)
	if len(quotes) != 1 {
		t.Fatalf("expected 1 quote, got %d", len(quotes))
	}
	qid := strconv.Itoa(quotes[0].ID)

	loadReq := httptest.NewRequest(http.MethodPost, "/load-quote", strings.NewReader("quote_id="+qid))
	loadReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(loadReq, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), loadReq)

	save2 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=VAT+XLSX&client_company_name=Klient+X&vat_rate=0"))
	save2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(save2, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), save2)

	// Export historical v1 (8% VAT, _v1 suffix).
	reqV1 := httptest.NewRequest(http.MethodGet, "/export-quote-excel?id="+qid+"&version=1", nil)
	attachSession(reqV1, app, u)
	wV1 := httptest.NewRecorder()
	handler.ServeHTTP(wV1, reqV1)
	if wV1.Code != http.StatusOK {
		t.Fatalf("v1 XLSX status = %d, want 200", wV1.Code)
	}
	if cd := wV1.Header().Get("Content-Disposition"); !strings.Contains(cd, "_v1.xlsx") {
		t.Errorf("v1 Content-Disposition = %q, want _v1.xlsx suffix", cd)
	}
	f1, err := excelize.OpenReader(bytes.NewReader(wV1.Body.Bytes()))
	if err != nil {
		t.Fatalf("open v1 xlsx: %v", err)
	}
	defer func() { _ = f1.Close() }()
	if gross, err := f1.CalcCellValue("Podsumowanie", "B18", excelize.Options{RawCellValue: true}); err != nil || gross != "108" {
		t.Errorf("v1 gross = (%q, %v), want 108", gross, err)
	}

	// Export v2 in EN without version param (latest -> no _v2 suffix, 0% VAT -> 100).
	reqLatestEN := httptest.NewRequest(http.MethodGet, "/export-quote-excel?id="+qid+"&lang=en", nil)
	attachSession(reqLatestEN, app, u)
	wLatestEN := httptest.NewRecorder()
	handler.ServeHTTP(wLatestEN, reqLatestEN)
	if wLatestEN.Code != http.StatusOK {
		t.Fatalf("latest EN XLSX status = %d, want 200", wLatestEN.Code)
	}
	if cd := wLatestEN.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, `attachment; filename="Quote_`) || strings.Contains(cd, "_v2") {
		t.Errorf("latest EN Content-Disposition = %q", cd)
	}
	f2, err := excelize.OpenReader(bytes.NewReader(wLatestEN.Body.Bytes()))
	if err != nil {
		t.Fatalf("open latest EN xlsx: %v", err)
	}
	defer func() { _ = f2.Close() }()
	if gross, err := f2.CalcCellValue("Summary", "B18", excelize.Options{RawCellValue: true}); err != nil || gross != "100" {
		t.Errorf("v2 EN gross = (%q, %v), want 100", gross, err)
	}

	// Verify UI pages contain /export-quote-excel links.
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/", "/export-quote-excel?id=" + qid},
		{"/quotes", "/export-quote-excel?id=" + qid},
		{"/quote-versions?id=" + qid, "/export-quote-excel?id=" + qid + "&amp;version=1"},
		{"/pdf-quote?id=" + qid, `id="download-excel-link"`},
		{"/pdf-quote?id=" + qid, "/export-quote-excel?id=" + qid + "&lang=pl"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		attachSession(req, app, u)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		body := w.Body.String()
		if w.Code != http.StatusOK || (!strings.Contains(body, tc.want) && !strings.Contains(html.UnescapeString(body), html.UnescapeString(tc.want))) {
			t.Errorf("GET %s (status=%d) missing %q", tc.path, w.Code, tc.want)
		}
	}
}

func TestExportQuoteExcelHandler_SharedQuoteAccess(t *testing.T) {
	app, store := newTestServer(t)
	ctx := context.Background()
	owner := seedUser(t, store, "xlsx_owner@test.com", "pass1234", false)
	viewer := seedUser(t, store, "xlsx_viewer@test.com", "pass1234", false)
	handler := app.routes()

	_ = store.SetSetting(ctx, "your_company_name", "Właściciel Sp. z o.o.", owner.ID)
	_ = store.SetSetting(ctx, "your_company_name", "Widz S.A.", viewer.ID)

	qidInt := int(seedQuote(t, store, owner.ID, "Shared Excel", []model.DBRecord{
		{Name: "Router", Value: "500.00", Quantity: 1, Markup: "10.00"},
	}))
	qid := strconv.Itoa(qidInt)

	if _, err := store.ShareQuote(ctx, qidInt, owner.ID, viewer.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote: %v", err)
	}

	// Shared list page shows Excel link.
	reqList := httptest.NewRequest(http.MethodGet, "/quotes?scope=shared", nil)
	attachSession(reqList, app, viewer)
	wList := httptest.NewRecorder()
	handler.ServeHTTP(wList, reqList)
	if wList.Code != http.StatusOK || !strings.Contains(wList.Body.String(), "/export-quote-excel?id="+qid) {
		t.Errorf("viewer /quotes?scope=shared missing /export-quote-excel link")
	}

	// View-only user exports using owner's company info.
	reqExp := httptest.NewRequest(http.MethodGet, "/export-quote-excel?id="+qid, nil)
	attachSession(reqExp, app, viewer)
	wExp := httptest.NewRecorder()
	handler.ServeHTTP(wExp, reqExp)
	if wExp.Code != http.StatusOK {
		t.Fatalf("viewer export status = %d, want 200", wExp.Code)
	}
	f, err := excelize.OpenReader(bytes.NewReader(wExp.Body.Bytes()))
	if err != nil {
		t.Fatalf("open viewer xlsx: %v", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows("Podsumowanie")
	if err != nil {
		t.Fatalf("GetRows(Podsumowanie): %v", err)
	}
	var joined strings.Builder
	for _, row := range rows {
		joined.WriteString(strings.Join(row, " "))
		joined.WriteByte('\n')
	}
	if !strings.Contains(joined.String(), "Właściciel Sp. z o.o.") || strings.Contains(joined.String(), "Widz S.A.") {
		t.Errorf("shared Excel export should use owner company info, got:\n%s", joined.String())
	}

	// Revoked share returns 404.
	if _, err := store.UnshareQuote(ctx, qidInt, owner.ID, viewer.ID); err != nil {
		t.Fatalf("UnshareQuote: %v", err)
	}
	reqRevoked := httptest.NewRequest(http.MethodGet, "/export-quote-excel?id="+qid, nil)
	attachSession(reqRevoked, app, viewer)
	wRevoked := httptest.NewRecorder()
	handler.ServeHTTP(wRevoked, reqRevoked)
	if wRevoked.Code != http.StatusNotFound {
		t.Errorf("revoked viewer export status = %d, want 404", wRevoked.Code)
	}
}
