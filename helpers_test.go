package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/medpd/quote-generator/internal/model"
)

func TestParseAndCalculateNetValue_FromNet(t *testing.T) {
	tests := []struct {
		name    string
		netStr  string
		want    float64
		wantErr bool
	}{
		{"valid net", "100", 100, false},
		{"valid net decimal", "99.99", 99.99, false},
		{"zero net", "0", 0, true},
		{"negative net", "-10", 0, true},
		{"non-numeric", "abc", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Form = map[string][]string{"value_net": {tt.netStr}}
			got, err := parseAndCalculateNetValue(req, model.DefaultVATRate/100.0)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && !approxEqual(got, tt.want) {
				t.Errorf("got %f, want %f", got, tt.want)
			}
		})
	}
}

func TestParseAndCalculateNetValue_FromGross(t *testing.T) {
	vatFrac := model.DefaultVATRate / 100.0
	tests := []struct {
		name     string
		grossStr string
		want     float64
		wantErr  bool
	}{
		{"valid gross", "123", 123 / (1 + vatFrac), false},
		{"zero gross", "0", 0, true},
		{"negative gross", "-50", 0, true},
		{"non-numeric", "abc", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Form = map[string][]string{"value_gross": {tt.grossStr}}
			got, err := parseAndCalculateNetValue(req, vatFrac)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && !approxEqual(got, tt.want) {
				t.Errorf("got %f, want %f", got, tt.want)
			}
		})
	}
}

func TestParseAndCalculateNetValue_NeitherProvided(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Form = map[string][]string{}
	_, err := parseAndCalculateNetValue(req, model.DefaultVATRate/100.0)
	if err == nil {
		t.Error("expected error when neither net nor gross provided")
	}
}

func TestParseAndCalculateNetValue_ValueSourceGrossOverridesStaleNet(t *testing.T) {
	vatFrac := model.DefaultVATRate / 100.0

	t.Run("gross source overrides stale net value", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Form = map[string][]string{
			"value_net":    {"100.00"},
			"value_gross":  {"246.00"},
			"value_source": {"gross"},
		}
		got, err := parseAndCalculateNetValue(req, vatFrac)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !approxEqual(got, 200.0) {
			t.Errorf("got %f, want 200.0", got)
		}
	})

	t.Run("gross source with invalid gross does not fall back to stale net", func(t *testing.T) {
		for _, badGross := range []string{"abc", "-5", "0"} {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Form = map[string][]string{
				"value_net":    {"100.00"},
				"value_gross":  {badGross},
				"value_source": {"gross"},
			}
			if _, err := parseAndCalculateNetValue(req, vatFrac); err == nil {
				t.Errorf("value_gross=%q with value_source=gross should error instead of using stale net", badGross)
			}
		}
	})

	t.Run("net source prefers net value", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Form = map[string][]string{
			"value_net":    {"150,50"},
			"value_gross":  {"123.00"},
			"value_source": {"net"},
		}
		got, err := parseAndCalculateNetValue(req, vatFrac)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !approxEqual(got, 150.50) {
			t.Errorf("got %f, want 150.50", got)
		}
	})

	t.Run("comma decimal in gross value", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Form = map[string][]string{
			"value_gross": {"123,00"},
		}
		got, err := parseAndCalculateNetValue(req, vatFrac)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !approxEqual(got, 100.0) {
			t.Errorf("got %f, want 100.0", got)
		}
	})
}

func TestParseAndCalculateNetValue_RejectsSubGroszAndSpecialFloats(t *testing.T) {
	vatFrac := model.DefaultVATRate / 100.0
	tests := []struct {
		name    string
		form    map[string][]string
		wantErr bool
	}{
		{"sub-grosz net rounds to 0.00", map[string][]string{"value_net": {"0.001"}}, true},
		{"sub-grosz gross rounds to 0.00", map[string][]string{"value_gross": {"0.004"}}, true},
		{"NaN net", map[string][]string{"value_net": {"NaN"}}, true},
		{"Inf net", map[string][]string{"value_net": {"Inf"}}, true},
		{"NaN gross", map[string][]string{"value_gross": {"NaN"}}, true},
		{"Inf gross", map[string][]string{"value_gross": {"Inf"}}, true},
		{"minimum valid 0.01 net", map[string][]string{"value_net": {"0.01"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Form = tt.form
			_, err := parseAndCalculateNetValue(req, vatFrac)
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestParseAndCalculateNetValue_FormattedPrices(t *testing.T) {
	vatFrac := model.DefaultVATRate / 100.0
	tests := []struct {
		name    string
		form    map[string][]string
		want    float64
		wantErr bool
	}{
		{
			name: "net with zl suffix no space",
			form: map[string][]string{"value_net": {"120zł"}},
			want: 120.0,
		},
		{
			name: "net with irregular space comma and zl",
			form: map[string][]string{"value_net": {"1 1120,20 zł"}},
			want: 11120.20,
		},
		{
			name: "gross with spaces and zl overriding stale net",
			form: map[string][]string{
				"value_net":    {"100.00"},
				"value_gross":  {"1 230,00 zł"},
				"value_source": {"gross"},
			},
			want: 1000.0,
		},
		{
			name: "gross with nbsp and PLN",
			form: map[string][]string{"value_gross": {"1\u00A0230,00\u00A0PLN"}},
			want: 1000.0,
		},
		{
			name:    "currency only rejected",
			form:    map[string][]string{"value_net": {"zł"}},
			wantErr: true,
		},
		{
			name:    "foreign currency rejected",
			form:    map[string][]string{"value_net": {"120 EUR"}},
			wantErr: true,
		},
		{
			name:    "spaces only rejected as empty",
			form:    map[string][]string{"value_net": {"   "}, "value_gross": {"\u00A0"}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Form = tt.form
			got, err := parseAndCalculateNetValue(req, vatFrac)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !approxEqual(got, tt.want) {
				t.Errorf("got %f, want %f", got, tt.want)
			}
		})
	}
}

func TestParseMarkupValue(t *testing.T) {
	tests := []struct {
		name    string
		markup  string
		want    float64
		wantErr bool
	}{
		{"empty", "", 0, false},
		{"zero", "0", 0, false},
		{"positive", "25.5", 25.5, false},
		{"negative", "-5", 0, true},
		{"non-numeric", "abc", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Form = map[string][]string{"markup": {tt.markup}}
			got, err := parseMarkupValue(req)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && !approxEqual(got, tt.want) {
				t.Errorf("got %f, want %f", got, tt.want)
			}
		})
	}
}

func TestParseFormID(t *testing.T) {
	tests := []struct {
		name    string
		val     string
		key     string
		want    int
		wantErr bool
	}{
		{"valid", "42", "id", 42, false},
		{"zero", "0", "id", 0, true},
		{"negative", "-1", "id", 0, true},
		{"non-numeric", "abc", "id", 0, true},
		{"empty", "", "id", 0, true},
		{"different key", "7", "record_id", 7, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Form = map[string][]string{tt.key: {tt.val}}
			got, err := parseFormID(req, tt.key)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRequirePost(t *testing.T) {
	t.Run("POST returns true", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		w := httptest.NewRecorder()
		if !requirePost(w, req, "/other") {
			t.Error("requirePost() = false for POST, want true")
		}
	})

	t.Run("GET redirects and returns false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		w := httptest.NewRecorder()
		if requirePost(w, req, "/redirect-target") {
			t.Error("requirePost() = true for GET, want false")
		}
		resp := w.Result()
		if resp.StatusCode != http.StatusSeeOther {
			t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusSeeOther)
		}
		if loc := resp.Header.Get("Location"); loc != "/redirect-target" {
			t.Errorf("Location = %q, want %q", loc, "/redirect-target")
		}
	})
}

func TestParseLogLevelAndSQLiteDSN(t *testing.T) {
	if parseLogLevel("debug") != slog.LevelDebug {
		t.Error("expected debug level")
	}
	if parseLogLevel("WARN") != slog.LevelWarn {
		t.Error("expected warn level")
	}
	if parseLogLevel("error") != slog.LevelError {
		t.Error("expected error level")
	}
	if parseLogLevel("") != slog.LevelInfo {
		t.Error("expected default info level")
	}
	dsn := sqliteDSN("/tmp/test.db")
	if !containsSubstr(dsn, "_foreign_keys=on") || !containsSubstr(dsn, "_journal_mode=WAL") || !containsSubstr(dsn, "_busy_timeout=5000") {
		t.Errorf("unexpected sqliteDSN: %q", dsn)
	}
}

func TestDefaultSettings(t *testing.T) {
	ds := defaultSettings()
	if ds["quote_footer"] != "Dziękujemy za zaufanie. Zapraszamy do współpracy." {
		t.Errorf("unexpected quote_footer: %q", ds["quote_footer"])
	}
	if ds["client_company_name"] != "Nazwa Firmy Klienta" {
		t.Errorf("unexpected client_company_name: %q", ds["client_company_name"])
	}
	if _, ok := ds["your_company_name"]; !ok {
		t.Error("missing your_company_name key")
	}
}

func TestFaviconHandler(t *testing.T) {
	app, _ := newTestServer(t)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if ct := w.Header().Get("Content-Type"); !containsSubstr(ct, "image/svg+xml") {
		t.Errorf("Content-Type = %q, want image/svg+xml", ct)
	}
	if !containsSubstr(w.Body.String(), "<svg") {
		t.Error("favicon response should contain embedded SVG markup")
	}
}

func TestNewCookieStore_GeneratesRandomKeyWhenUnset(t *testing.T) {
	t.Setenv("SESSION_KEY", "")
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	s1 := newCookieStore(logger)
	s2 := newCookieStore(logger)

	// Two ephemeral stores created without SESSION_KEY must not share a static key.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	sess, err := s1.Get(req, "session-name")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	sess.Values["user_id"] = 42
	if err := sess.Save(req, w); err != nil {
		t.Fatalf("save session: %v", err)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range w.Result().Cookies() {
		req2.AddCookie(c)
	}
	if _, err := s2.Get(req2, "session-name"); err == nil {
		t.Error("expected cookie signed by first ephemeral store to fail verification on second ephemeral store")
	}
}

func TestCurrentUser_WithUser(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	u := &model.User{ID: 1, Email: "test@test.com", IsAdmin: true}
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, u))
	got := currentUser(req)
	if got != u {
		t.Errorf("currentUser() = %v, want %v", got, u)
	}
}

func TestCurrentUser_NoUser(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	got := currentUser(req)
	if got != nil {
		t.Errorf("currentUser() = %v, want nil", got)
	}
}

func TestRedirectFlash(t *testing.T) {
	t.Run("plain path", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		redirectFlash(w, req, "error", "/target", "something went wrong")
		resp := w.Result()
		if resp.StatusCode != http.StatusSeeOther {
			t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusSeeOther)
		}
		loc := resp.Header.Get("Location")
		if loc != "/target?error=something+went+wrong" {
			t.Errorf("Location = %q, want /target?error=something+went+wrong", loc)
		}
	})

	t.Run("path with existing query parameter", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		redirectFlash(w, req, "error", "/new?edit=5", "bad value")
		loc := w.Result().Header.Get("Location")
		if loc != "/new?edit=5&error=bad+value" {
			t.Errorf("Location = %q, want /new?edit=5&error=bad+value", loc)
		}
	})
}

func TestRender_ErrorReturns500(t *testing.T) {
	app, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	app.render(w, req, "nonexistent.html", nil)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestSanitizeCSVCell(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"normal", "normal"},
		{"", ""},
		{"=SUM(A1:A2)", "'=SUM(A1:A2)"},
		{"+1+1", "'+1+1"},
		{"-cmd", "'-cmd"},
		{"@evil", "'@evil"},
	}
	for _, tt := range tests {
		if got := sanitizeCSVCell(tt.in); got != tt.want {
			t.Errorf("sanitizeCSVCell(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestHealthHandler(t *testing.T) {
	app, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	app.healthHandler(w, req)
	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	body := w.Body.String()
	if !containsSubstr(body, `"status":"ok"`) {
		t.Errorf("body = %q, missing ok status", body)
	}
}

func TestAppCSSHandler(t *testing.T) {
	app, _ := newTestServer(t)
	handler := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/static/app.css", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if ct := w.Header().Get("Content-Type"); !containsSubstr(ct, "text/css") {
		t.Errorf("Content-Type = %q, want text/css", ct)
	}
	if w.Body.Len() == 0 {
		t.Error("expected non-empty compiled CSS")
	}
}

func containsSubstr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
