package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSettingsHandler_GET(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "set@test.com", "pass", false)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestSettingsHandler_POST_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "set2@test.com", "pass", false)
	handler := app.routes()

	form := "your_company_name=MyCo&client_company_name=ClientCo&your_company_address=Addr&your_company_email=me@co.com&quote_footer=Thanks"
	req := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}

	val, _ := store.GetSetting(context.Background(), "your_company_name", u.ID)
	if val != "MyCo" {
		t.Errorf("setting your_company_name = %q, want MyCo", val)
	}
}

func TestSettingsHandler_POST_EmptyCompanyNames(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "set3@test.com", "pass", false)
	handler := app.routes()

	form := "your_company_name=&client_company_name=&quote_footer=test"
	req := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect (with error)", w.Code)
	}
}

func TestSettingsChangePasswordHandler_Success(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "cph@test.com", "pass", false)
	handler := app.routes()

	form := "current_password=pass&new_password=newpass123&confirm_password=newpass123"
	req := httptest.NewRequest(http.MethodPost, "/settings/change-password", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect", w.Code)
	}
}

func TestSettingsChangePasswordHandler_WrongCurrent(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "cph2@test.com", "pass", false)
	handler := app.routes()

	form := "current_password=wrong&new_password=newpass123&confirm_password=newpass123"
	req := httptest.NewRequest(http.MethodPost, "/settings/change-password", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect with error", w.Code)
	}
}

func TestSettingsChangePasswordHandler_MismatchedPasswords(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "cph3@test.com", "pass", false)
	handler := app.routes()

	form := "current_password=pass&new_password=abc123&confirm_password=xyz789"
	req := httptest.NewRequest(http.MethodPost, "/settings/change-password", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect with error", w.Code)
	}
}

func TestSettingsChangePasswordHandler_TooShort(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "cph4@test.com", "pass", false)
	handler := app.routes()

	form := "current_password=pass&new_password=ab&confirm_password=ab"
	req := httptest.NewRequest(http.MethodPost, "/settings/change-password", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(req, app, u)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want redirect with error", w.Code)
	}
}

func TestSettingsHandler_DefaultVATRate(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "setvat@test.com", "pass", false)
	handler := app.routes()

	t.Run("save valid default VAT rate", func(t *testing.T) {
		form := "your_company_name=MyCo&client_company_name=ClientCo&default_vat_rate=8"
		req := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		attachSession(req, app, u)

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "message=") {
			t.Fatalf("got status=%d loc=%q, want success redirect", w.Code, w.Header().Get("Location"))
		}

		val, _ := store.GetSetting(context.Background(), "default_vat_rate", u.ID)
		if val != "8" {
			t.Errorf("default_vat_rate = %q, want 8", val)
		}

		// GET /settings should render the saved value
		getReq := httptest.NewRequest(http.MethodGet, "/settings", nil)
		attachSession(getReq, app, u)
		getW := httptest.NewRecorder()
		handler.ServeHTTP(getW, getReq)
		if getW.Code != http.StatusOK || !strings.Contains(getW.Body.String(), `value="8"`) {
			t.Errorf("GET /settings did not render default_vat_rate=8")
		}
	})

	for _, bad := range []string{"-1", "150", "abc"} {
		t.Run("reject invalid VAT "+bad, func(t *testing.T) {
			form := "your_company_name=MyCo&client_company_name=ClientCo&default_vat_rate=" + bad
			req := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			attachSession(req, app, u)

			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "error=") {
				t.Errorf("bad VAT %q: got status=%d loc=%q, want error redirect", bad, w.Code, w.Header().Get("Location"))
			}
			val, _ := store.GetSetting(context.Background(), "default_vat_rate", u.ID)
			if val != "8" {
				t.Errorf("default_vat_rate mutated to %q on invalid input", val)
			}
		})
	}
}

func TestSettingsHandler_DefaultVATClearsStaleEmptyDraftOverride(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "setvatclear@test.com", "pass", false)
	handler := app.routes()
	ctx := context.Background()

	// 1. User clicks 8% VAT on an empty draft -> creates draft_meta row with vat_rate=8
	reqDraftVAT := httptest.NewRequest(http.MethodPost, "/draft-vat", strings.NewReader("vat_rate=8"))
	reqDraftVAT.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqDraftVAT, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), reqDraftVAT)
	if got := app.activeDraftVATRate(ctx, u.ID); !approxEqual(got, 8) {
		t.Fatalf("activeDraftVATRate = %v, want 8", got)
	}

	// 2. Updating default_vat_rate to 5% in /settings must take effect on the empty draft
	reqSet := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader("your_company_name=MyCo&client_company_name=ClientCo&default_vat_rate=5"))
	reqSet.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqSet, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), reqSet)
	if got := app.activeDraftVATRate(ctx, u.ID); !approxEqual(got, 5) {
		t.Errorf("activeDraftVATRate after settings change on empty draft = %v, want 5", got)
	}

	// 3. With items in the draft and an explicit draft VAT of 8%, changing settings to 23% must preserve the draft's 8%
	seedRecord(t, store, u.ID, "Active Draft Item", "100.00", 1, "0.00")
	reqDraftVAT2 := httptest.NewRequest(http.MethodPost, "/draft-vat", strings.NewReader("vat_rate=8"))
	reqDraftVAT2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqDraftVAT2, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), reqDraftVAT2)

	reqSet2 := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader("your_company_name=MyCo&client_company_name=ClientCo&default_vat_rate=23"))
	reqSet2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachSession(reqSet2, app, u)
	handler.ServeHTTP(httptest.NewRecorder(), reqSet2)
	if got := app.activeDraftVATRate(ctx, u.ID); !approxEqual(got, 8) {
		t.Errorf("activeDraftVATRate for non-empty draft = %v, want 8", got)
	}
}
