package server

import (
	"bytes"
	"context"
	"encoding/csv"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
	storePkg "github.com/medpd/quote-generator/internal/store"
)

func TestLanguageHandler_CookiePersistenceAndOpenRedirectProtection(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "lang@test.com", "pass1234", false)
	handler := app.routes()

	t.Run("unauthenticated sets lang cookie and preserves safe query", func(t *testing.T) {
		form := url.Values{
			"lang":     {"en"},
			"redirect": {"/quotes?status=won&error=old&message=stale"},
		}
		req := httptest.NewRequest(http.MethodPost, "/language", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303", w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "/quotes?status=won" {
			t.Errorf("Location = %q, want /quotes?status=won", loc)
		}
		var langCookie *http.Cookie
		for _, c := range w.Result().Cookies() {
			if c.Name == langCookieName {
				langCookie = c
			}
		}
		if langCookie == nil || langCookie.Value != "en" {
			t.Fatalf("expected lang=en cookie, got %+v", langCookie)
		}
	})

	t.Run("authenticated persists user language setting", func(t *testing.T) {
		form := url.Values{
			"lang":     {"en"},
			"redirect": {"/print-quote?id=7&version=2"},
		}
		req := httptest.NewRequest(http.MethodPost, "/language", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		attachSession(req, app, u)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303", w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "/print-quote?id=7&version=2" {
			t.Errorf("Location = %q, want /print-quote?id=7&version=2", loc)
		}
		saved, err := store.GetSetting(context.Background(), "language", u.ID)
		if err != nil || saved != "en" {
			t.Errorf("saved language setting = %q (err=%v), want en", saved, err)
		}
	})

	t.Run("unsupported language ignored without setting cookie", func(t *testing.T) {
		form := url.Values{
			"lang":     {"xx"},
			"redirect": {"/settings"},
		}
		req := httptest.NewRequest(http.MethodPost, "/language", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/settings" {
			t.Fatalf("got status=%d loc=%q, want 303 /settings", w.Code, w.Header().Get("Location"))
		}
		for _, c := range w.Result().Cookies() {
			if c.Name == langCookieName {
				t.Errorf("must not set cookie for unsupported lang, got %+v", c)
			}
		}
	})

	t.Run("open redirects sanitized to /", func(t *testing.T) {
		for _, bad := range []string{"https://evil.com/phish", "//evil.com", `\\evil.com`, "javascript:alert(1)"} {
			form := url.Values{
				"lang":     {"pl"},
				"redirect": {bad},
			}
			req := httptest.NewRequest(http.MethodPost, "/language", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if loc := w.Header().Get("Location"); loc != "/" {
				t.Errorf("bad redirect %q resolved to %q, want /", bad, loc)
			}
		}
	})
}

func TestLanguageResolutionPriority(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "prio@test.com", "pass1234", false)
	handler := app.routes()

	// 1. No DB setting, no cookie, Accept-Language: en-US,en;q=0.9 -> English
	req1 := httptest.NewRequest(http.MethodGet, "/login", nil)
	req1.Header.Set("Accept-Language", "en-US,en;q=0.9")
	w1 := httptest.NewRecorder()
	handler.ServeHTTP(w1, req1)
	if !strings.Contains(w1.Body.String(), `<html lang="en"`) {
		t.Errorf("expected Accept-Language en-US to render lang=en")
	}

	// 2. Cookie overrides Accept-Language
	req2 := httptest.NewRequest(http.MethodGet, "/login", nil)
	req2.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req2.AddCookie(&http.Cookie{Name: langCookieName, Value: "pl"})
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	if !strings.Contains(w2.Body.String(), `<html lang="pl"`) {
		t.Errorf("expected lang=pl cookie to override Accept-Language")
	}

	// 3. DB setting overrides cookie and Accept-Language
	if err := store.SetSetting(context.Background(), "language", "en", u.ID); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.Header.Set("Accept-Language", "pl-PL,pl;q=0.9")
	req3.AddCookie(&http.Cookie{Name: langCookieName, Value: "pl"})
	attachSession(req3, app, u)
	w3 := httptest.NewRecorder()
	handler.ServeHTTP(w3, req3)
	if !strings.Contains(w3.Body.String(), `<html lang="en"`) {
		t.Errorf("expected DB language=en setting to override cookie and Accept-Language")
	}
}

func TestAllPagesRenderInPolishAndEnglishWithProperNumberFormatting(t *testing.T) {
	app, store := newTestServer(t)
	admin := seedUser(t, store, "i18n_admin@test.com", "pass1234", true)
	handler := app.routes()
	ctx := context.Background()

	// Seed draft items with 4-digit (1500) and 5-digit (12500.50) amounts to verify Alingua grouping rules.
	seedRecord(t, store, admin.ID, "FourDigit", "1500.00", 1, "0.00")
	seedRecord(t, store, admin.ID, "FiveDigit", "12500.50", 1, "0.00")

	// Seed saved quote with 12500.50 net -> 15375.62 gross (23% VAT)
	qid, err := store.SaveQuoteFromDraftTx(ctx, storePkg.QuoteSaveInput{
		UserID:      admin.ID,
		Name:        "Server Quote",
		Client:      model.ClientSnapshot{CompanyName: "ACME"},
		QuoteNumber: model.GenerateQuoteNumber(admin.ID, testLocation()),
		VATRate:     23.0,
		TotalValue:  12500.50,
		TotalVAT:    15375.62,
		Items: []model.DBRecord{
			{Name: "FiveDigit", Value: "12500.50", Quantity: 1, Markup: "0.00"},
			{Name: "FourDigit", Value: "1500.00", Quantity: 1, Markup: "0.00"},
		},
	})
	if err != nil {
		t.Fatalf("SaveQuoteFromDraftTx: %v", err)
	}
	// Re-seed draft so dashboard & /new render draft numbers too.
	seedRecord(t, store, admin.ID, "DraftFour", "1500.00", 1, "0.00")
	seedRecord(t, store, admin.ID, "DraftFive", "12500.50", 1, "0.00")

	qidStr := strconv.FormatInt(qid, 10)
	pages := []string{
		"/login",
		"/signup",
		"/",
		"/new",
		"/quotes",
		"/quotes?scope=shared",
		"/clients",
		"/share-quote?id=" + qidStr,
		"/quote-versions?id=" + qidStr,
		"/pdf-quote?id=" + qidStr,
		"/print-quote?id=" + qidStr,
		"/print-quote-alt?id=" + qidStr,
		"/settings",
		"/admin/",
		"/admin/users",
		"/admin/quotes",
		"/admin/users/create",
	}

	for _, lang := range []string{"pl", "en"} {
		if err := store.SetSetting(ctx, "language", lang, admin.ID); err != nil {
			t.Fatalf("SetSetting language=%s: %v", lang, err)
		}
		for _, path := range pages {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(&http.Cookie{Name: langCookieName, Value: lang})
			if path != "/login" && path != "/signup" {
				attachSession(req, app, admin)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("[%s] GET %s status = %d, want 200", lang, path, w.Code)
				continue
			}
			body := w.Body.String()
			wantLangAttr := `<html lang="` + lang + `"`
			if !strings.Contains(body, wantLangAttr) {
				t.Errorf("[%s] GET %s missing %s", lang, path, wantLangAttr)
			}
			if strings.Contains(body, "Internal Server Error") {
				t.Errorf("[%s] GET %s returned template error", lang, path)
			}

			// Verify Alingua Polish vs English formatting on numeric pages.
			switch path {
			case "/print-quote?id=" + qidStr, "/print-quote-alt?id=" + qidStr:
				if lang == "pl" {
					if !strings.Contains(body, "1500,00\u00a0PLN") || !strings.Contains(body, "12\u00a0500,50\u00a0PLN") {
						t.Errorf("[pl] GET %s missing Alingua-formatted Polish prices", path)
					}
					if strings.Contains(body, "1500.00 PLN") || strings.Contains(body, "12500.50 PLN") {
						t.Errorf("[pl] GET %s leaked dot-decimal prices", path)
					}
				} else {
					if !strings.Contains(body, "PLN\u00a01,500.00") || !strings.Contains(body, "PLN\u00a012,500.50") {
						t.Errorf("[en] GET %s missing English-formatted prices", path)
					}
				}
			case "/new":
				if lang == "pl" {
					if !strings.Contains(body, ">1500,00<") || !strings.Contains(body, ">12\u00a0500,50<") {
						t.Errorf("[pl] GET /new missing Alingua-formatted table prices")
					}
				} else {
					if !strings.Contains(body, ">1,500.00<") || !strings.Contains(body, ">12,500.50<") {
						t.Errorf("[en] GET /new missing English-formatted table prices")
					}
				}
			case "/quote-versions?id=" + qidStr:
				if lang == "pl" {
					if !strings.Contains(body, "12\u00a0500,50\u00a0PLN") {
						t.Errorf("[pl] GET %s missing Polish version total", path)
					}
				} else {
					if !strings.Contains(body, "PLN\u00a012,500.50") {
						t.Errorf("[en] GET %s missing English version total", path)
					}
				}
			}
		}
	}
}

func TestCSVExportAndExcelImportInEnglish(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "csv_en@test.com", "pass1234", false)
	handler := app.routes()
	ctx := context.Background()

	seedQuote(t, store, u.ID, "EN Quote", []model.DBRecord{
		{Name: "Item EN", Value: "12500.50", Quantity: 1, Markup: "10.25"},
	})

	// Polish CSV uses comma decimal and Polish headers.
	_ = store.SetSetting(ctx, "language", "pl", u.ID)
	plReq := httptest.NewRequest(http.MethodGet, "/export-quotes-csv", nil)
	attachSession(plReq, app, u)
	plW := httptest.NewRecorder()
	handler.ServeHTTP(plW, plReq)
	plRows, err := csv.NewReader(strings.NewReader(plW.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse PL CSV: %v", err)
	}
	if plRows[0][0] != "ID Oferty" || plRows[1][10] != "12500,50" || plRows[1][12] != "10,25" {
		t.Errorf("unexpected PL CSV: header0=%q val=%q markup=%q", plRows[0][0], plRows[1][10], plRows[1][12])
	}

	// English CSV uses dot decimal and English headers.
	_ = store.SetSetting(ctx, "language", "en", u.ID)
	enReq := httptest.NewRequest(http.MethodGet, "/export-quotes-csv", nil)
	attachSession(enReq, app, u)
	enW := httptest.NewRecorder()
	handler.ServeHTTP(enW, enReq)
	enRows, err := csv.NewReader(strings.NewReader(enW.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse EN CSV: %v", err)
	}
	if enRows[0][0] != "Quote ID" || enRows[1][10] != "12500.50" || enRows[1][12] != "10.25" || enRows[1][15] != "Active" {
		t.Errorf("unexpected EN CSV: header0=%q val=%q markup=%q status=%q", enRows[0][0], enRows[1][10], enRows[1][12], enRows[1][15])
	}

	// English Excel template download and preview round-trip.
	tmplReq := httptest.NewRequest(http.MethodGet, "/import/template.xlsx", nil)
	attachSession(tmplReq, app, u)
	tmplW := httptest.NewRecorder()
	handler.ServeHTTP(tmplW, tmplReq)
	if tmplW.Code != http.StatusOK || !strings.Contains(tmplW.Header().Get("Content-Disposition"), "quote-template.xlsx") {
		t.Fatalf("GET /import/template.xlsx in EN failed: status=%d cd=%q", tmplW.Code, tmplW.Header().Get("Content-Disposition"))
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", "quote-template.xlsx")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(tmplW.Body.Bytes())
	_ = mw.Close()

	prevReq := httptest.NewRequest(http.MethodPost, "/import/preview", &buf)
	prevReq.Header.Set("Content-Type", mw.FormDataContentType())
	attachSession(prevReq, app, u)
	prevW := httptest.NewRecorder()
	handler.ServeHTTP(prevW, prevReq)
	if prevW.Code != http.StatusOK || !strings.Contains(prevW.Body.String(), "Sample 2U Server") {
		t.Errorf("POST /import/preview in EN failed: status=%d body=%s", prevW.Code, prevW.Body.String())
	}
}

func TestCommaDecimalInputsAndSettingsLanguage(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "comma@test.com", "pass1234", false)
	handler := app.routes()
	ctx := context.Background()

	// Save language=pl and default_vat_rate=7,5 via /settings.
	setForm := url.Values{
		"language":            {"en"},
		"your_company_name":   {"MyCo"},
		"client_company_name": {"ClientCo"},
		"default_vat_rate":    {"7,5"},
	}
	setReq := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(setForm.Encode()))
	setReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(setReq, app, u)
	setW := httptest.NewRecorder()
	handler.ServeHTTP(setW, setReq)
	if setW.Code != http.StatusSeeOther || !strings.Contains(setW.Header().Get("Location"), "Settings+saved") {
		t.Fatalf("POST /settings got status=%d loc=%q", setW.Code, setW.Header().Get("Location"))
	}
	if lang, _ := store.GetSetting(ctx, "language", u.ID); lang != "en" {
		t.Errorf("saved language = %q, want en", lang)
	}
	if vat, _ := store.GetSetting(ctx, "default_vat_rate", u.ID); vat != "7.5" {
		t.Errorf("saved default_vat_rate = %q, want 7.5", vat)
	}

	// Switch back to Polish and verify default_vat_rate input renders with comma decimal "7,5".
	_ = store.SetSetting(ctx, "language", "pl", u.ID)
	getSetReq := httptest.NewRequest(http.MethodGet, "/settings", nil)
	attachSession(getSetReq, app, u)
	getSetW := httptest.NewRecorder()
	handler.ServeHTTP(getSetW, getSetReq)
	if !strings.Contains(getSetW.Body.String(), `value="7,5"`) {
		t.Errorf("GET /settings in PL should render default_vat_rate value=\"7,5\"")
	}

	// Submit item with comma markup "12,5".
	addForm := url.Values{
		"name":      {"Laptop"},
		"value_net": {"1500,00"},
		"quantity":  {"1"},
		"markup":    {"12,5"},
	}
	addReq := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader(addForm.Encode()))
	addReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(addReq, app, u)
	addW := httptest.NewRecorder()
	handler.ServeHTTP(addW, addReq)
	if addW.Code != http.StatusSeeOther || addW.Header().Get("Location") != "/new" {
		t.Fatalf("POST /add comma markup got status=%d loc=%q", addW.Code, addW.Header().Get("Location"))
	}

	recs, _ := store.GetAll(ctx, u.ID)
	if len(recs) != 1 || recs[0].Value != "1500.00" || recs[0].Markup != "12.50" {
		t.Fatalf("unexpected stored record: %+v", recs)
	}

	// Verify /new in PL displays markup "12,50%" and edit form has value="12,50".
	newReq := httptest.NewRequest(http.MethodGet, "/new?edit="+strconv.Itoa(recs[0].ID), nil)
	attachSession(newReq, app, u)
	newW := httptest.NewRecorder()
	handler.ServeHTTP(newW, newReq)
	body := newW.Body.String()
	if !strings.Contains(body, "12,50%") || !strings.Contains(body, `id="markup-edit" name="markup" value="12,50"`) {
		t.Errorf("GET /new?edit in PL should render comma markup 12,50%% and input value=\"12,50\"")
	}
}
