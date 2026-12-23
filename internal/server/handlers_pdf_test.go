package server

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/hex"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/medpd/quote-generator/internal/model"
)

func TestExportQuotePDFHandler_AuthAndIsolation(t *testing.T) {
	app, store := newTestServer(t)
	u1 := seedUser(t, store, "pdf1@test.com", "pass1234", false)
	u2 := seedUser(t, store, "pdf2@test.com", "pass1234", false)
	handler := app.routes()

	qid := seedQuote(t, store, u1.ID, "Secret Offer", []model.DBRecord{
		{Name: "Item A", Value: "100.00", Quantity: 1, Markup: "0.00"},
	})

	// Unauthenticated redirects to /login.
	reqAnon := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+strconv.FormatInt(qid, 10), nil)
	wAnon := httptest.NewRecorder()
	handler.ServeHTTP(wAnon, reqAnon)
	if wAnon.Code != http.StatusFound || wAnon.Header().Get("Location") != "/login" {
		t.Errorf("unauthenticated got status=%d loc=%q, want 302 /login", wAnon.Code, wAnon.Header().Get("Location"))
	}

	// Cross-user access returns 404.
	reqOther := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+strconv.FormatInt(qid, 10), nil)
	attachSession(reqOther, app, u2)
	wOther := httptest.NewRecorder()
	handler.ServeHTTP(wOther, reqOther)
	if wOther.Code != http.StatusNotFound {
		t.Errorf("cross-user got status=%d, want 404", wOther.Code)
	}

	// POST rejected with 405.
	reqPost := httptest.NewRequest(http.MethodPost, "/export-quote-pdf?id="+strconv.FormatInt(qid, 10), nil)
	attachSession(reqPost, app, u1)
	wPost := httptest.NewRecorder()
	handler.ServeHTTP(wPost, reqPost)
	if wPost.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST got status=%d, want 405", wPost.Code)
	}
}

func TestExportQuotePDFHandler_ValidationErrors(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "pdfval@test.com", "pass1234", false)
	handler := app.routes()

	qid := strconv.FormatInt(seedQuote(t, store, u.ID, "Valid Quote", []model.DBRecord{
		{Name: "Widget", Value: "50.00", Quantity: 1, Markup: "0.00"},
	}), 10)

	badQueries := []struct {
		name string
		path string
		want int
	}{
		{"invalid id", "/export-quote-pdf?id=abc", http.StatusBadRequest},
		{"missing quote", "/export-quote-pdf?id=99999", http.StatusNotFound},
		{"invalid version", "/export-quote-pdf?id=" + qid + "&version=0", http.StatusBadRequest},
		{"missing version", "/export-quote-pdf?id=" + qid + "&version=99", http.StatusNotFound},
		{"invalid layout", "/export-quote-pdf?id=" + qid + "&layout=fancy", http.StatusBadRequest},
		{"invalid issue_date", "/export-quote-pdf?id=" + qid + "&issue_date=22.12.2026", http.StatusBadRequest},
		{"invalid valid_until", "/export-quote-pdf?id=" + qid + "&valid_until=not-a-date", http.StatusBadRequest},
		{"invalid hide", "/export-quote-pdf?id=" + qid + "&hide=unit_net,secret", http.StatusBadRequest},
		{"invalid disposition", "/export-quote-pdf?id=" + qid + "&disposition=popup", http.StatusBadRequest},
		{"invalid lang", "/export-quote-pdf?id=" + qid + "&lang=xx", http.StatusBadRequest},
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

func TestExportQuotePDFHandler_HeadersOptionsAndVersionVAT(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "pdfopts@test.com", "pass1234", false)
	handler := app.routes()
	ctx := context.Background()

	// Configure company and save quote v1 at 8% VAT.
	_ = store.SetSetting(ctx, "your_company_name", "Firma Testowa", u.ID)
	_ = store.SetSetting(ctx, "default_vat_rate", "8", u.ID)
	seedRecord(t, store, u.ID, "Usługa 8%", "100.00", 1, "0.00")

	save1 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=VAT+PDF&client_company_name=Klient+ABC"))
	save1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(save1, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), save1)

	quotes, _ := store.GetAllQuotes(ctx, u.ID)
	if len(quotes) != 1 {
		t.Fatalf("expected 1 quote, got %d", len(quotes))
	}
	qid := strconv.Itoa(quotes[0].ID)

	// Load and save v2 at 0% VAT.
	loadReq := httptest.NewRequest(http.MethodPost, "/load-quote", strings.NewReader("quote_id="+qid))
	loadReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(loadReq, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), loadReq)

	save2 := httptest.NewRequest(http.MethodPost, "/save-quote", strings.NewReader("quote_name=VAT+PDF&client_company_name=Klient+ABC&vat_rate=0"))
	save2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(save2, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), save2)

	// Default attachment PDF in PL for historical v1 (immutable 8% VAT -> 108,00 PLN).
	reqV1 := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+qid+"&version=1&issue_date=2026-12-22&valid_until=2027-01-15&hide=warranty,unit_gross", nil)
	attachSession(reqV1, app, u)
	wV1 := httptest.NewRecorder()
	handler.ServeHTTP(wV1, reqV1)

	if wV1.Code != http.StatusOK {
		t.Fatalf("v1 PDF status = %d, want 200", wV1.Code)
	}
	if ct := wV1.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type = %q, want application/pdf", ct)
	}
	if cc := wV1.Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("Cache-Control = %q, want private, no-store", cc)
	}
	if cd := wV1.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, `attachment; filename="Oferta_`) {
		t.Errorf("Content-Disposition = %q, want attachment Oferta_...", cd)
	}
	if xfo := wV1.Header().Get("X-Frame-Options"); xfo != "DENY" {
		t.Errorf("attachment X-Frame-Options = %q, want DENY", xfo)
	}
	if !bytes.HasPrefix(wV1.Body.Bytes(), []byte("%PDF-1.")) {
		t.Fatalf("body is not a valid PDF")
	}
	textV1 := extractServerPDFText(wV1.Body.Bytes())
	if !strings.Contains(textV1, "108,00\u00a0PLN") || !strings.Contains(textV1, "22.12.2026") || !strings.Contains(textV1, "15.01.2027") {
		t.Errorf("v1 PDF missing expected 8%% total or custom dates:\n%s", textV1)
	}
	if strings.Contains(textV1, "GWARANCJA") || strings.Contains(textV1, "CENA JDN. BRUTTO") {
		t.Errorf("v1 PDF should omit hidden columns")
	}

	// Inline EN override for v2 (0% VAT -> PLN 100.00).
	reqV2 := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+qid+"&version=2&lang=en&disposition=inline", nil)
	attachSession(reqV2, app, u)
	wV2 := httptest.NewRecorder()
	handler.ServeHTTP(wV2, reqV2)
	if wV2.Code != http.StatusOK {
		t.Fatalf("v2 PDF status = %d, want 200", wV2.Code)
	}
	if cd := wV2.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, `inline; filename="Quote_`) || !strings.Contains(cd, ".pdf") || strings.Contains(cd, "_v2") {
		t.Errorf("v2 Content-Disposition = %q", cd)
	}
	if xfo := wV2.Header().Get("X-Frame-Options"); xfo != "SAMEORIGIN" {
		t.Errorf("inline X-Frame-Options = %q, want SAMEORIGIN", xfo)
	}
	if csp := wV2.Header().Get("Content-Security-Policy"); csp != "frame-ancestors 'self'" {
		t.Errorf("inline Content-Security-Policy = %q, want frame-ancestors 'self'", csp)
	}
	textV2 := extractServerPDFText(wV2.Body.Bytes())
	if !strings.Contains(textV2, "PLN\u00a0100.00") || !strings.Contains(textV2, "COMMERCIAL QUOTE") {
		t.Errorf("v2 EN PDF missing expected content:\n%s", textV2)
	}

	// Save default_pdf_layout=classic in /settings and confirm omitted ?layout= uses Classic.
	setForm := url.Values{
		"your_company_name":   {"Firma Testowa"},
		"client_company_name": {"Klient ABC"},
		"default_vat_rate":    {"23"},
		"default_pdf_layout":  {"classic"},
	}
	reqSet := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(setForm.Encode()))
	reqSet.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqSet, app, u)
	wSet := httptest.NewRecorder()
	handler.ServeHTTP(wSet, reqSet)
	if wSet.Code != http.StatusSeeOther {
		t.Fatalf("POST /settings status = %d, want 303", wSet.Code)
	}

	if got, _ := store.GetSetting(ctx, "default_pdf_layout", u.ID); got != "classic" {
		t.Fatalf("saved default_pdf_layout = %q, want classic", got)
	}

	reqDefault := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+qid, nil)
	attachSession(reqDefault, app, u)
	wDefault := httptest.NewRecorder()
	handler.ServeHTTP(wDefault, reqDefault)
	if wDefault.Code != http.StatusOK {
		t.Fatalf("default layout PDF status = %d, want 200", wDefault.Code)
	}
	if textDef := extractServerPDFText(wDefault.Body.Bytes()); !strings.Contains(textDef, "OFERTA") {
		t.Errorf("expected classic layout heading OFERTA when default_pdf_layout=classic")
	}

	// Verify UI list pages use /pdf-quote and omit legacy print links, while print/settings pages stay intact.
	for _, tc := range []struct {
		path    string
		want    string
		forbids []string
	}{
		{"/", "/pdf-quote?id=" + qid, []string{"/print-quote?id=", "/print-quote-alt?id="}},
		{"/quotes", "/pdf-quote?id=" + qid, []string{"/print-quote?id=", "/print-quote-alt?id="}},
		{"/quote-versions?id=" + qid, "/pdf-quote?id=" + qid + "&amp;version=1", []string{"/print-quote?id=", "/print-quote-alt?id="}},
		{"/print-quote?id=" + qid, `id="download-pdf-link"`, nil},
		{"/print-quote-alt?id=" + qid, `id="download-pdf-link"`, nil},
		{"/settings", `name="default_pdf_layout"`, nil},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		attachSession(req, app, u)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		body := w.Body.String()
		if w.Code != http.StatusOK || (!strings.Contains(body, tc.want) && !strings.Contains(html.UnescapeString(body), html.UnescapeString(tc.want))) {
			t.Errorf("GET %s (status=%d) missing %q", tc.path, w.Code, tc.want)
		}
		for _, bad := range tc.forbids {
			if strings.Contains(body, bad) {
				t.Errorf("GET %s should not contain %q", tc.path, bad)
			}
		}
	}
}

func TestPDFPreviewHandler_AuthValidationAndRendering(t *testing.T) {
	app, store := newTestServer(t)
	owner := seedUser(t, store, "preview_owner@test.com", "pass1234", false)
	other := seedUser(t, store, "preview_other@test.com", "pass1234", false)
	viewer := seedUser(t, store, "preview_viewer@test.com", "pass1234", false)
	handler := app.routes()
	ctx := context.Background()

	qidInt := int(seedQuote(t, store, owner.ID, "Preview Quote", []model.DBRecord{
		{Name: "Router", Value: "500.00", Quantity: 2, Markup: "0.00", Gwarancja: "24 mies."},
	}))
	qid := strconv.Itoa(qidInt)

	// Unauthenticated redirects to /login.
	reqAnon := httptest.NewRequest(http.MethodGet, "/pdf-quote?id="+qid, nil)
	wAnon := httptest.NewRecorder()
	handler.ServeHTTP(wAnon, reqAnon)
	if wAnon.Code != http.StatusFound || wAnon.Header().Get("Location") != "/login" {
		t.Errorf("unauthenticated got status=%d loc=%q, want 302 /login", wAnon.Code, wAnon.Header().Get("Location"))
	}

	// Cross-user access returns 404.
	reqOther := httptest.NewRequest(http.MethodGet, "/pdf-quote?id="+qid, nil)
	attachSession(reqOther, app, other)
	wOther := httptest.NewRecorder()
	handler.ServeHTTP(wOther, reqOther)
	if wOther.Code != http.StatusNotFound {
		t.Errorf("cross-user got status=%d, want 404", wOther.Code)
	}

	// POST rejected with 405.
	reqPost := httptest.NewRequest(http.MethodPost, "/pdf-quote?id="+qid, nil)
	attachSession(reqPost, app, owner)
	wPost := httptest.NewRecorder()
	handler.ServeHTTP(wPost, reqPost)
	if wPost.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST got status=%d, want 405", wPost.Code)
	}

	// Validation errors.
	badQueries := []struct {
		name string
		path string
		want int
	}{
		{"invalid id", "/pdf-quote?id=abc", http.StatusBadRequest},
		{"missing quote", "/pdf-quote?id=99999", http.StatusNotFound},
		{"invalid version", "/pdf-quote?id=" + qid + "&version=0", http.StatusBadRequest},
		{"missing version", "/pdf-quote?id=" + qid + "&version=99", http.StatusNotFound},
		{"invalid layout", "/pdf-quote?id=" + qid + "&layout=fancy", http.StatusBadRequest},
		{"invalid lang", "/pdf-quote?id=" + qid + "&lang=xx", http.StatusBadRequest},
		{"invalid issue_date", "/pdf-quote?id=" + qid + "&issue_date=bad", http.StatusBadRequest},
		{"invalid valid_until", "/pdf-quote?id=" + qid + "&valid_until=bad", http.StatusBadRequest},
		{"invalid hide", "/pdf-quote?id=" + qid + "&hide=secret", http.StatusBadRequest},
	}
	for _, tc := range badQueries {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			attachSession(req, app, owner)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Errorf("GET %s status = %d, want %d", tc.path, w.Code, tc.want)
			}
		})
	}

	// Valid preview with all query overrides.
	validPath := "/pdf-quote?id=" + qid + "&version=1&layout=classic&lang=en&issue_date=2026-12-22&valid_until=2027-01-15&hide=warranty,unit_gross,subject"
	reqValid := httptest.NewRequest(http.MethodGet, validPath, nil)
	attachSession(reqValid, app, owner)
	wValid := httptest.NewRecorder()
	handler.ServeHTTP(wValid, reqValid)
	if wValid.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", validPath, wValid.Code)
	}
	rawBody := wValid.Body.String()
	body := html.UnescapeString(rawBody)

	wantInline := "/export-quote-pdf?disposition=inline&hide=unit_gross%2Cwarranty%2Csubject&id=" + qid + "&issue_date=2026-12-22&lang=en&layout=classic&valid_until=2027-01-15&version=1"
	wantAttach := "/export-quote-pdf?disposition=attachment&hide=unit_gross%2Cwarranty%2Csubject&id=" + qid + "&issue_date=2026-12-22&lang=en&layout=classic&valid_until=2027-01-15&version=1"
	for _, want := range []string{
		`id="pdf-preview-frame"`,
		`id="download-pdf-link"`,
		`id="open-pdf-tab-link"`,
		`id="hide-unit-net"`,
		`id="hide-unit-gross"`,
		`id="hide-line-net"`,
		`id="hide-line-gross"`,
		`id="hide-warranty"`,
		`id="hide-subject"`,
		`value="2026-12-22"`,
		`value="2027-01-15"`,
		`href="/quote-versions?id=` + qid + `"`,
		`src="` + wantInline + `"`,
		`href="` + wantAttach + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("preview response missing %q", want)
		}
	}

	assertAttrChecked := func(snippet string, wantChecked bool) {
		idx := strings.Index(rawBody, snippet)
		if idx < 0 {
			t.Errorf("missing element containing %q", snippet)
			return
		}
		end := strings.Index(rawBody[idx:], ">")
		if end < 0 {
			t.Errorf("unterminated tag for %q", snippet)
			return
		}
		tag := rawBody[idx : idx+end+1]
		hasChecked := strings.Contains(tag, "checked")
		if hasChecked != wantChecked {
			t.Errorf("element %q checked=%v, want %v (tag=%s)", snippet, hasChecked, wantChecked, tag)
		}
	}
	assertAttrChecked(`value="classic"`, true)
	assertAttrChecked(`value="modern"`, false)
	assertAttrChecked(`id="hide-unit-gross"`, true)
	assertAttrChecked(`id="hide-warranty"`, true)
	assertAttrChecked(`id="hide-subject"`, true)
	assertAttrChecked(`id="hide-unit-net"`, false)
	assertAttrChecked(`id="hide-line-net"`, false)
	assertAttrChecked(`id="hide-line-gross"`, false)
	if !strings.Contains(rawBody, `<option value="en" selected>`) {
		t.Errorf("expected English option selected in PDF language dropdown")
	}

	// Verify /export-quote-pdf honors hide=subject in modern layout.
	reqShownSubj := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+qid+"&layout=modern", nil)
	attachSession(reqShownSubj, app, owner)
	wShownSubj := httptest.NewRecorder()
	handler.ServeHTTP(wShownSubj, reqShownSubj)
	if wShownSubj.Code != http.StatusOK {
		t.Fatalf("modern PDF shown subject status = %d, want 200", wShownSubj.Code)
	}
	if !strings.Contains(extractServerPDFText(wShownSubj.Body.Bytes()), "Dotyczy:") {
		t.Errorf("modern PDF without hide=subject should include Dotyczy:")
	}

	reqHideSubj := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+qid+"&layout=modern&hide=subject", nil)
	attachSession(reqHideSubj, app, owner)
	wHideSubj := httptest.NewRecorder()
	handler.ServeHTTP(wHideSubj, reqHideSubj)
	if wHideSubj.Code != http.StatusOK {
		t.Fatalf("modern PDF hidden subject status = %d, want 200", wHideSubj.Code)
	}
	if strings.Contains(extractServerPDFText(wHideSubj.Body.Bytes()), "Dotyczy:") {
		t.Errorf("modern PDF with hide=subject should omit Dotyczy:")
	}

	// Shared quote viewer uses viewer's default_pdf_layout, sees owner attribution and shared back link.
	if err := store.SetSetting(ctx, "default_pdf_layout", "classic", viewer.ID); err != nil {
		t.Fatalf("SetSetting viewer default_pdf_layout: %v", err)
	}
	if _, err := store.ShareQuote(ctx, qidInt, owner.ID, viewer.ID, model.SharePermissionView); err != nil {
		t.Fatalf("ShareQuote: %v", err)
	}
	reqViewer := httptest.NewRequest(http.MethodGet, "/pdf-quote?id="+qid, nil)
	attachSession(reqViewer, app, viewer)
	wViewer := httptest.NewRecorder()
	handler.ServeHTTP(wViewer, reqViewer)
	if wViewer.Code != http.StatusOK {
		t.Fatalf("viewer GET /pdf-quote status = %d, want 200", wViewer.Code)
	}
	viewerBody := wViewer.Body.String()
	if !strings.Contains(viewerBody, owner.Email) || !strings.Contains(viewerBody, `href="/quotes?scope=shared"`) {
		t.Errorf("viewer preview missing owner attribution or shared back link")
	}
	if !strings.Contains(viewerBody, `data-default-layout="classic"`) {
		t.Errorf("viewer preview should use viewer's default_pdf_layout=classic")
	}

	// Revoked share returns 404.
	if _, err := store.UnshareQuote(ctx, qidInt, owner.ID, viewer.ID); err != nil {
		t.Fatalf("UnshareQuote: %v", err)
	}
	reqRevoked := httptest.NewRequest(http.MethodGet, "/pdf-quote?id="+qid, nil)
	attachSession(reqRevoked, app, viewer)
	wRevoked := httptest.NewRecorder()
	handler.ServeHTTP(wRevoked, reqRevoked)
	if wRevoked.Code != http.StatusNotFound {
		t.Errorf("revoked viewer GET /pdf-quote status = %d, want 404", wRevoked.Code)
	}
}

var (
	srvPDFObjHdrRe = regexp.MustCompile(`(\d+)\s+0\s+obj\b`)
	srvPDFLengthRe = regexp.MustCompile(`/Length\s+(\d+)`)
	srvBFCharRe    = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	srvBFRangeRe   = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	srvHexOpRe     = regexp.MustCompile(`<(?:[0-9A-Fa-f]+)>\s*Tj|\[[^\]]*\]\s*TJ`)
	srvHexStrRe    = regexp.MustCompile(`<([0-9A-Fa-f]+)>`)
)

func extractServerPDFText(data []byte) string {
	decomp := func(raw []byte) []byte {
		r, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			return raw
		}
		defer func() { _ = r.Close() }()
		out, err := io.ReadAll(r)
		if err != nil {
			return raw
		}
		return out
	}

	type objEntry struct {
		dict   string
		stream []byte
	}
	objs := make(map[string]objEntry)
	for _, idx := range srvPDFObjHdrRe.FindAllSubmatchIndex(data, -1) {
		id := string(data[idx[2]:idx[3]])
		rest := data[idx[1]:]
		endIdx := bytes.Index(rest, []byte("endobj"))
		if endIdx < 0 {
			continue
		}
		sm := bytes.Index(rest, []byte("stream"))
		if sm >= 0 && sm < endIdx {
			dict := string(rest[:sm])
			after := rest[sm+len("stream"):]
			if len(after) >= 2 && after[0] == '\r' && after[1] == '\n' {
				after = after[2:]
			} else if len(after) >= 1 && (after[0] == '\n' || after[0] == '\r') {
				after = after[1:]
			}
			if lm := srvPDFLengthRe.FindStringSubmatch(dict); lm != nil {
				if n, err := strconv.Atoi(lm[1]); err == nil && n >= 0 && n <= len(after) {
					objs[id] = objEntry{dict: dict, stream: after[:n]}
					continue
				}
			}
		}
		objs[id] = objEntry{dict: string(rest[:endIdx])}
	}

	fontToUni := make(map[string]string)
	fNameToFont := make(map[string]string)
	toUniRe := regexp.MustCompile(`/ToUnicode\s+(\d+)\s+0\s+R`)
	fontRefRe := regexp.MustCompile(`/F(\d+)\s+(\d+)\s+0\s+R`)
	fontSelRe := regexp.MustCompile(`/F(\d+)\s+[\d.]+\s+Tf`)

	for id, obj := range objs {
		if um := toUniRe.FindStringSubmatch(obj.dict); um != nil {
			fontToUni[id] = um[1]
		}
		for _, fm := range fontRefRe.FindAllStringSubmatch(obj.dict, -1) {
			fNameToFont["F"+fm[1]] = fm[2]
		}
	}

	cmaps := make(map[string]map[uint16]string)
	for fn, fObj := range fNameToFont {
		uniID, ok := fontToUni[fObj]
		if !ok || len(objs[uniID].stream) == 0 {
			continue
		}
		s := string(decomp(objs[uniID].stream))
		cm := make(map[uint16]string)
		if st := strings.Index(s, "beginbfchar"); st >= 0 {
			if en := strings.Index(s[st:], "endbfchar"); en >= 0 {
				for _, bm := range srvBFCharRe.FindAllStringSubmatch(s[st:st+en], -1) {
					cid, err := strconv.ParseUint(bm[1], 16, 16)
					if err != nil {
						continue
					}
					b, err := hex.DecodeString(bm[2])
					if err != nil || len(b)%2 != 0 {
						continue
					}
					units := make([]uint16, len(b)/2)
					for i := range units {
						units[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
					}
					cm[uint16(cid)] = string(utf16.Decode(units))
				}
			}
		}
		if st := strings.Index(s, "beginbfrange"); st >= 0 {
			if en := strings.Index(s[st:], "endbfrange"); en >= 0 {
				for _, bm := range srvBFRangeRe.FindAllStringSubmatch(s[st:st+en], -1) {
					lo, err1 := strconv.ParseUint(bm[1], 16, 16)
					hi, err2 := strconv.ParseUint(bm[2], 16, 16)
					base, err3 := strconv.ParseUint(bm[3], 16, 16)
					if err1 != nil || err2 != nil || err3 != nil {
						continue
					}
					for cid := lo; cid <= hi; cid++ {
						cm[uint16(cid)] = string(rune(base + (cid - lo)))
					}
				}
			}
		}
		cmaps[fn] = cm
	}

	var out strings.Builder
	for _, obj := range objs {
		if len(obj.stream) == 0 {
			continue
		}
		stream := decomp(obj.stream)
		if !bytes.Contains(stream, []byte("BT")) || bytes.Contains(stream, []byte("begincmap")) {
			continue
		}
		text := string(stream)
		type tok struct {
			pos  int
			kind string
			val  string
		}
		var toks []tok
		for _, fm := range fontSelRe.FindAllStringSubmatchIndex(text, -1) {
			toks = append(toks, tok{pos: fm[0], kind: "f", val: "F" + text[fm[2]:fm[3]]})
		}
		for _, tm := range srvHexOpRe.FindAllStringIndex(text, -1) {
			toks = append(toks, tok{pos: tm[0], kind: "t", val: text[tm[0]:tm[1]]})
		}
		for i := 1; i < len(toks); i++ {
			for j := i; j > 0 && toks[j].pos < toks[j-1].pos; j-- {
				toks[j], toks[j-1] = toks[j-1], toks[j]
			}
		}
		active := ""
		for _, tk := range toks {
			if tk.kind == "f" {
				active = tk.val
				continue
			}
			cm := cmaps[active]
			for _, hs := range srvHexStrRe.FindAllStringSubmatch(tk.val, -1) {
				raw, err := hex.DecodeString(hs[1])
				if err != nil {
					continue
				}
				for i := 0; i+1 < len(raw); i += 2 {
					cid := uint16(raw[i])<<8 | uint16(raw[i+1])
					out.WriteString(cm[cid])
				}
			}
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func TestExportQuotePDFHandler_DescriptionShownAndLinkHidden(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "pdf_dl@test.com", "pass1234", false)
	handler := app.routes()

	qid := seedQuote(t, store, u.ID, "Offer DL", []model.DBRecord{
		{
			Name:        "Switch 48p",
			Value:       "2400.00",
			Quantity:    1,
			Markup:      "5.00",
			Gwarancja:   "24 mies.",
			Description: "Zarządzalny switch L3 z obsługą PoE+",
			Link:        "https://secret-distributor.example/sku-777",
			Comments:    "INTERNAL_COST_NOTE_XYZ",
		},
	})

	for _, layout := range []string{"modern", "classic"} {
		req := httptest.NewRequest(http.MethodGet, "/export-quote-pdf?id="+strconv.FormatInt(qid, 10)+"&layout="+layout, nil)
		attachSession(req, app, u)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("layout=%s status=%d, want 200", layout, w.Code)
		}
		text := extractServerPDFText(w.Body.Bytes())
		if !strings.Contains(text, "Zarządzalny switch L3") {
			t.Errorf("layout=%s PDF missing item description:\n%s", layout, text)
		}
		if strings.Contains(text, "secret-distributor.example") || strings.Contains(text, "INTERNAL_COST_NOTE_XYZ") {
			t.Errorf("layout=%s PDF leaked internal link/comment", layout)
		}
		if bytes.Contains(w.Body.Bytes(), []byte("secret-distributor.example")) || bytes.Contains(w.Body.Bytes(), []byte("INTERNAL_COST_NOTE_XYZ")) {
			t.Errorf("layout=%s raw PDF leaked internal link/comment", layout)
		}
	}
}
