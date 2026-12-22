package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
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
			got, err := parseAndCalculateNetValue(req, defaultVATRate/100.0)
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
	vatFrac := defaultVATRate / 100.0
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
	_, err := parseAndCalculateNetValue(req, defaultVATRate/100.0)
	if err == nil {
		t.Error("expected error when neither net nor gross provided")
	}
}

func TestParseAndCalculateNetValue_ValueSourceGrossOverridesStaleNet(t *testing.T) {
	vatFrac := defaultVATRate / 100.0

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
	vatFrac := defaultVATRate / 100.0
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

func TestParsePrice(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    float64
		wantErr bool
	}{
		{"integer", "120", 120, false},
		{"dot decimal", "99.99", 99.99, false},
		{"comma decimal", "99,99", 99.99, false},
		{"leading comma decimal", ",50", 0.5, false},
		{"leading dot decimal", ".50", 0.5, false},
		{"space thousands", "1 200", 1200, false},
		{"space thousands with comma", "1 200,50", 1200.5, false},
		{"irregular space and currency", "1 1120,20 zł", 11120.2, false},
		{"irregular space without currency", "1 1120,20", 11120.2, false},
		{"no space before zl", "120zł", 120, false},
		{"space before zl", "120 zł", 120, false},
		{"zl with dot", "120 zł.", 120, false},
		{"uppercase ZL", "120 ZŁ", 120, false},
		{"ascii zl", "120zl", 120, false},
		{"ascii zl with space and dot", "120,50 zl.", 120.5, false},
		{"PLN suffix", "1 250,00 PLN", 1250, false},
		{"PLN suffix no space", "1250PLN", 1250, false},
		{"PLN prefix", "PLN 1 250,50", 1250.5, false},
		{"zl prefix", "zł 99,99", 99.99, false},
		{"nbsp and currency", "1\u00A0234,56\u00A0zł", 1234.56, false},
		{"narrow nbsp and thin space", "1\u202F234\u2009567,89 zł", 1234567.89, false},
		{"spaces around comma", " 1 200 , 50 zł ", 1200.5, false},
		{"polish dash notation", "120,-", 120, false},
		{"polish dash notation with currency", "1 200,- zł", 1200, false},
		{"dot thousands comma decimal", "1.234,56 zł", 1234.56, false},
		{"comma thousands dot decimal", "1,234.56", 1234.56, false},
		{"multi dot thousands comma decimal", "1.234.567,89", 1234567.89, false},
		{"multi comma thousands", "1,234,567", 1234567, false},
		{"multi dot thousands", "1.234.567", 1234567, false},
		{"empty", "", 0, true},
		{"spaces only", "   \u00A0  ", 0, true},
		{"currency only zl", "zł", 0, true},
		{"currency only PLN", "PLN", 0, true},
		{"letters", "abc", 0, true},
		{"foreign currency EUR", "120 EUR", 0, true},
		{"foreign currency USD symbol", "$120", 0, true},
		{"duplicate currency", "120 zł zł", 0, true},
		{"trailing garbage", "120abc", 0, true},
		{"bad comma grouping", "12,34,56", 0, true},
		{"bad dot grouping", "1.2.3", 0, true},
		{"bad mixed grouping", "1.23,45", 0, true},
		{"double dot", "1..2", 0, true},
		{"double comma", "1,,2", 0, true},
		{"dot only", ".", 0, true},
		{"comma only", ",", 0, true},
		{"dash suffix only", ",-", 0, true},
		{"NaN", "NaN", 0, true},
		{"Inf", "Inf", 0, true},
		{"scientific notation", "1e5", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePrice(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parsePrice(%q) err = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && !approxEqual(got, tt.want) {
				t.Errorf("parsePrice(%q) = %f, want %f", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseAndCalculateNetValue_FormattedPrices(t *testing.T) {
	vatFrac := defaultVATRate / 100.0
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

func TestDbRecordsToDisplayRecords(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	dbRecords := []DBRecord{
		{ID: 1, Name: "Item A", Value: "100.00", Quantity: 2, Markup: "10.00"},
		{ID: 2, Name: "Item B", Value: "50.00", Quantity: 1, Markup: "0.00"},
	}
	records, totals := dbRecordsToDisplayRecords(context.Background(), logger, dbRecords, defaultVATRate)

	if len(records) != 2 {
		t.Fatalf("got %d records, want 2", len(records))
	}

	if records[0].Name != "Item A" || records[0].Value != 100.0 || records[0].Quantity != 2 || records[0].Markup != 10.0 {
		t.Errorf("record[0] = %+v, unexpected", records[0])
	}
	if records[1].Name != "Item B" || records[1].Value != 50.0 {
		t.Errorf("record[1] = %+v, unexpected", records[1])
	}

	// Item A: line total = 100*2=200, markup = (100*0.1)*2=20, withMarkup = 110*2=220, withVAT = 220*1.23=270.6
	// Item B: line total = 50*1=50, markup = 0, withMarkup = 50*1=50, withVAT = 50*1.23=61.5
	if !approxEqual(totals.SumTotalValue, 250) {
		t.Errorf("SumTotalValue = %f, want 250", totals.SumTotalValue)
	}
	if !approxEqual(totals.SumTotalMarkup, 20) {
		t.Errorf("SumTotalMarkup = %f, want 20", totals.SumTotalMarkup)
	}
	if !approxEqual(totals.SumTotalValueWithMarkup, 270) {
		t.Errorf("SumTotalValueWithMarkup = %f, want 270", totals.SumTotalValueWithMarkup)
	}

	expectedVAT := totals.SumTotalValueWithVAT - totals.SumTotalValueWithMarkup
	if !approxEqual(totals.SumVAT, expectedVAT) {
		t.Errorf("SumVAT = %f, want %f", totals.SumVAT, expectedVAT)
	}
}

func TestDbRecordsToDisplayRecords_Empty(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	records, totals := dbRecordsToDisplayRecords(context.Background(), logger, nil, defaultVATRate)
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
	if totals.SumTotalValue != 0 {
		t.Errorf("expected zero totals, got %+v", totals)
	}
}

func TestDbRecordsToDisplayRecords_InvalidValues(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	dbRecords := []DBRecord{
		{ID: 1, Name: "Bad", Value: "notanumber", Quantity: 1, Markup: "alsoBad"},
	}
	records, totals := dbRecordsToDisplayRecords(context.Background(), logger, dbRecords, defaultVATRate)
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Value != 0 || records[0].Markup != 0 {
		t.Errorf("expected 0 for invalid value/markup, got value=%f markup=%f", records[0].Value, records[0].Markup)
	}
	if totals.SumTotalValue != 0 {
		t.Errorf("SumTotalValue = %f, want 0", totals.SumTotalValue)
	}
}

func TestDbRecordsToDisplayRecords_ExactGroszeTotals(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	dbRecords := []DBRecord{
		{ID: 1, Name: "A", Value: "33.33", Quantity: 1, Markup: "10.00"},
		{ID: 2, Name: "B", Value: "33.33", Quantity: 1, Markup: "10.00"},
		{ID: 3, Name: "C", Value: "33.33", Quantity: 1, Markup: "10.00"},
	}

	records, totals := dbRecordsToDisplayRecords(context.Background(), logger, dbRecords, defaultVATRate)

	var sumLinesG int64
	for _, r := range records {
		sumLinesG += toGrosze(r.LineTotalValueWithMarkup())
	}
	if sumLinesG != toGrosze(totals.SumTotalValueWithMarkup) {
		t.Errorf("displayed line sum (%d gr) != SumTotalValueWithMarkup (%d gr)", sumLinesG, toGrosze(totals.SumTotalValueWithMarkup))
	}
	if !approxEqual(totals.SumTotalValueWithMarkup, 109.98) {
		t.Errorf("SumTotalValueWithMarkup = %.2f, want 109.98", totals.SumTotalValueWithMarkup)
	}
	if !approxEqual(totals.SumTotalValue+totals.SumTotalMarkup, totals.SumTotalValueWithMarkup) {
		t.Errorf("base + markup != net with markup: %.2f + %.2f != %.2f", totals.SumTotalValue, totals.SumTotalMarkup, totals.SumTotalValueWithMarkup)
	}
	if !approxEqual(totals.SumTotalValueWithMarkup+totals.SumVAT, totals.SumTotalValueWithVAT) {
		t.Errorf("net + VAT != gross: %.2f + %.2f != %.2f", totals.SumTotalValueWithMarkup, totals.SumVAT, totals.SumTotalValueWithVAT)
	}
}

func TestParseVATRate(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    float64
		wantErr bool
	}{
		{"standard 23", "23", 23, false},
		{"reduced 8", "8", 8, false},
		{"zero", "0", 0, false},
		{"max 100", "100", 100, false},
		{"decimal dot", "7.5", 7.5, false},
		{"decimal comma", " 7,25 ", 7.25, false},
		{"rounds to 2 decimals", "7.256", 7.26, false},
		{"empty", "", 0, true},
		{"negative", "-1", 0, true},
		{"over 100", "100.01", 0, true},
		{"non-numeric", "abc", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseVATRate(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseVATRate(%q) err=%v, wantErr=%v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && !approxEqual(got, tt.want) {
				t.Errorf("parseVATRate(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestDbRecordsToDisplayRecords_CustomVAT(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	dbRecords := []DBRecord{
		{ID: 1, Name: "Item", Value: "100.00", Quantity: 2, Markup: "0.00"},
	}

	tests := []struct {
		name      string
		vatRate   float64
		wantVAT   float64
		wantGross float64
	}{
		{"8% VAT", 8, 16.00, 216.00},
		{"0% VAT", 0, 0.00, 200.00},
		{"7.5% VAT", 7.5, 15.00, 215.00},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recs, totals := dbRecordsToDisplayRecords(context.Background(), logger, dbRecords, tt.vatRate)
			if len(recs) != 1 || !approxEqual(recs[0].VATRate, tt.vatRate) {
				t.Fatalf("record VATRate mismatch: %+v", recs)
			}
			if !approxEqual(totals.SumVAT, tt.wantVAT) {
				t.Errorf("SumVAT = %.2f, want %.2f", totals.SumVAT, tt.wantVAT)
			}
			if !approxEqual(totals.SumTotalValueWithVAT, tt.wantGross) {
				t.Errorf("SumTotalValueWithVAT = %.2f, want %.2f", totals.SumTotalValueWithVAT, tt.wantGross)
			}
		})
	}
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
	u := &User{ID: 1, Email: "test@test.com", IsAdmin: true}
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
