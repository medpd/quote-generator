package i18n

import (
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

var fmtVerbRe = regexp.MustCompile(`%(?:\[\d+\])?[+#\- 0]*(?:\d+)?(?:\.\d+)?[bcdeEfFgGoqstTvwxX%]`)

func extractFmtVerbs(s string) []string {
	matches := fmtVerbRe.FindAllString(s, -1)
	var out []string
	for _, m := range matches {
		if m == "%%" {
			continue
		}
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

func TestAllLocalesHaveCompleteKeys(t *testing.T) {
	b := Default()
	langs := b.SupportedLanguages()
	if len(langs) < 2 {
		t.Fatalf("expected at least 2 embedded locales, got %d", len(langs))
	}

	ref := b.locales[DefaultLang]
	if ref == nil {
		t.Fatalf("default locale %q missing", DefaultLang)
	}

	for _, opt := range langs {
		loc := b.locales[opt.Code]
		if loc == nil {
			t.Fatalf("locale %q missing from map", opt.Code)
		}
		if loc.Format.DecimalSep == "" || loc.Format.CurrencyCode == "" || loc.Format.DateLayout == "" || loc.Format.DateTimeLayout == "" {
			t.Errorf("locale %q has incomplete FormatConfig: %+v", opt.Code, loc.Format)
		}
		if loc.Format.CurrencyPosition != "prefix" && loc.Format.CurrencyPosition != "suffix" {
			t.Errorf("locale %q has invalid currency_position: %q", opt.Code, loc.Format.CurrencyPosition)
		}

		for k, refVal := range ref.Messages {
			// Plural keys are validated separately because Polish has .one/.few/.many while English has .one/.other.
			if strings.HasPrefix(k, "dashboard.draft_items.") {
				continue
			}
			val, ok := loc.Messages[k]
			if !ok {
				t.Errorf("locale %q missing key %q", opt.Code, k)
				continue
			}
			if val == "" {
				t.Errorf("locale %q has empty value for key %q", opt.Code, k)
				continue
			}
			refVerbs := extractFmtVerbs(refVal)
			gotVerbs := extractFmtVerbs(val)
			if len(refVerbs) != len(gotVerbs) {
				t.Errorf("locale %q key %q verbs = %v, want %v (ref=%q, got=%q)", opt.Code, k, gotVerbs, refVerbs, refVal, val)
				continue
			}
			for i := range refVerbs {
				if refVerbs[i] != gotVerbs[i] {
					t.Errorf("locale %q key %q verb[%d] = %q, want %q", opt.Code, k, i, gotVerbs[i], refVerbs[i])
				}
			}
		}

		for k := range loc.Messages {
			if _, ok := ref.Messages[k]; !ok {
				// Allow .other when default locale uses Polish plural categories.
				if k == "dashboard.draft_items.other" {
					continue
				}
				t.Errorf("locale %q has extra key %q not present in default locale %q", opt.Code, k, DefaultLang)
			}
		}
	}
}

func TestDropInThirdLanguage(t *testing.T) {
	plBytes, err := localesFS.ReadFile("locales/pl.json")
	if err != nil {
		t.Fatalf("read pl.json: %v", err)
	}
	enBytes, err := localesFS.ReadFile("locales/en.json")
	if err != nil {
		t.Fatalf("read en.json: %v", err)
	}
	deJSON := `{
		"code": "de",
		"name": "German",
		"native_name": "Deutsch",
		"order": 3,
		"plural_rule": "one_other",
		"format": {
			"decimal_sep": ",",
			"thousands_sep": ".",
			"min_grouping_digits": 4,
			"currency_code": "EUR",
			"currency_position": "suffix",
			"currency_space": "\u00a0",
			"percent_space": "\u00a0",
			"date_layout": "02.01.2006",
			"datetime_layout": "02.01.2006 15:04",
			"js_date_format": "DD.MM.YYYY"
		},
		"messages": {
			"nav.dashboard": "Übersicht",
			"dashboard.draft_items.one": "%s Position im Entwurf",
			"dashboard.draft_items.other": "%s Positionen im Entwurf"
		}
	}`

	fsys := fstest.MapFS{
		"locales/pl.json": &fstest.MapFile{Data: plBytes},
		"locales/en.json": &fstest.MapFile{Data: enBytes},
		"locales/de.json": &fstest.MapFile{Data: []byte(deJSON)},
	}

	b, err := NewBundleFromFS(fsys)
	if err != nil {
		t.Fatalf("NewBundleFromFS: %v", err)
	}

	langs := b.SupportedLanguages()
	if len(langs) != 3 {
		t.Fatalf("got %d languages, want 3", len(langs))
	}
	if langs[0].Code != "pl" || langs[1].Code != "en" || langs[2].Code != "de" {
		t.Errorf("unexpected language order: %+v", langs)
	}
	if !b.IsSupported("de") {
		t.Error("expected de to be supported")
	}
	if got, ok := b.MatchAcceptLanguage("fr-FR,de-AT;q=0.8,en;q=0.5"); !ok || got != "de" {
		t.Errorf("MatchAcceptLanguage = (%q, %v), want (de, true)", got, ok)
	}

	loc := b.Localizer("de", time.UTC)
	if got := loc.T("nav.dashboard"); got != "Übersicht" {
		t.Errorf("T(nav.dashboard) = %q, want Übersicht", got)
	}
	// Missing key falls back to English.
	if got := loc.T("nav.quotes"); got != "Quotes" {
		t.Errorf("fallback T(nav.quotes) = %q, want Quotes", got)
	}
	if got := loc.Money(12345.67); got != "12.345,67\u00a0EUR" {
		t.Errorf("de Money = %q, want 12.345,67 EUR", got)
	}
	if got := loc.Percent(23); got != "23\u00a0%" {
		t.Errorf("de Percent = %q, want '23 %%'", got)
	}
	if got := loc.Tn("dashboard.draft_items", 1); got != "1 Position im Entwurf" {
		t.Errorf("de Tn(1) = %q", got)
	}
	if got := loc.Tn("dashboard.draft_items", 5); got != "5 Positionen im Entwurf" {
		t.Errorf("de Tn(5) = %q", got)
	}
}

func TestMatchAcceptLanguage(t *testing.T) {
	b := Default()
	tests := []struct {
		header string
		want   string
		ok     bool
	}{
		{"", "", false},
		{"fr-FR,de;q=0.8", "", false},
		{"en-US,en;q=0.9", "en", true},
		{"pl-PL,pl;q=0.9,en;q=0.8", "pl", true},
		{"fr;q=0.9,en-GB;q=0.7,pl;q=0.5", "en", true},
		{"en;q=0,pl;q=0.5", "pl", true},
		{"en;q=0.5,pl;q=0.8", "pl", true},
		{"en;q=invalid,pl;q=0.4", "pl", true},
		{"*,en;q=0.2", "en", true},
	}
	for _, tt := range tests {
		got, ok := b.MatchAcceptLanguage(tt.header)
		if got != tt.want || ok != tt.ok {
			t.Errorf("MatchAcceptLanguage(%q) = (%q, %v), want (%q, %v)", tt.header, got, ok, tt.want, tt.ok)
		}
	}
}

func TestResolve(t *testing.T) {
	b := Default()
	tests := []struct {
		in, want string
	}{
		{"pl", "pl"},
		{"PL", "pl"},
		{"pl-PL", "pl"},
		{"en", "en"},
		{"en_US", "en"},
		{"de", "pl"},
		{"", "pl"},
	}
	for _, tt := range tests {
		if got := b.Resolve(tt.in); got != tt.want {
			t.Errorf("Resolve(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPluralization(t *testing.T) {
	b := Default()
	pl := b.Localizer("pl", time.UTC)
	plTests := []struct {
		n    int
		want string
	}{
		{0, "0 rekordów w roboczym projekcie oferty"},
		{1, "1 rekord w roboczym projekcie oferty"},
		{2, "2 rekordy w roboczym projekcie oferty"},
		{4, "4 rekordy w roboczym projekcie oferty"},
		{5, "5 rekordów w roboczym projekcie oferty"},
		{12, "12 rekordów w roboczym projekcie oferty"},
		{14, "14 rekordów w roboczym projekcie oferty"},
		{22, "22 rekordy w roboczym projekcie oferty"},
		{25, "25 rekordów w roboczym projekcie oferty"},
		{100, "100 rekordów w roboczym projekcie oferty"},
		{102, "102 rekordy w roboczym projekcie oferty"},
	}
	for _, tt := range plTests {
		if got := pl.Tn("dashboard.draft_items", tt.n); got != tt.want {
			t.Errorf("pl Tn(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}

	en := b.Localizer("en", time.UTC)
	enTests := []struct {
		n    int
		want string
	}{
		{0, "0 items in the current quote draft"},
		{1, "1 item in the current quote draft"},
		{2, "2 items in the current quote draft"},
		{1500, "1,500 items in the current quote draft"},
	}
	for _, tt := range enTests {
		if got := en.Tn("dashboard.draft_items", tt.n); got != tt.want {
			t.Errorf("en Tn(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestStatusAndActivityLabels(t *testing.T) {
	b := Default()
	pl := b.Localizer("pl", time.UTC)
	en := b.Localizer("en", time.UTC)

	if got := pl.StatusLabel(model.QuoteStatusActive); got != "Aktywna" {
		t.Errorf("pl active = %q", got)
	}
	if got := en.StatusLabel(model.QuoteStatusActive); got != "Active" {
		t.Errorf("en active = %q", got)
	}
	if got := en.StatusLabel(model.QuoteStatusWon); got != "Won" {
		t.Errorf("en won = %q", got)
	}
	if got := en.StatusLabel(model.QuoteStatusArchived); got != "Archived" {
		t.Errorf("en archived = %q", got)
	}
	if got := en.StatusLabel("unknown"); got != "Active" {
		t.Errorf("en unknown status = %q, want Active", got)
	}
	if got := pl.ActivityLabel(model.ActionAdd); got != "Dodano" {
		t.Errorf("pl add = %q", got)
	}
	if got := en.ActivityLabel(model.ActionAdd); got != "Added" {
		t.Errorf("en add = %q", got)
	}
	if got := en.ActivityLabel("custom_action"); got != "custom_action" {
		t.Errorf("unknown action = %q, want custom_action", got)
	}
	if got := pl.ActivityLabel(model.ActionShareQuote); got != "Udostępniono ofertę" {
		t.Errorf("pl share_quote = %q", got)
	}
	if got := en.ActivityLabel(model.ActionUnshareQuote); got != "Revoked quote share" {
		t.Errorf("en unshare_quote = %q", got)
	}
	if got := pl.SharePermissionLabel(model.SharePermissionView); got != "Podgląd" {
		t.Errorf("pl permission view = %q", got)
	}
	if got := pl.SharePermissionLabel(model.SharePermissionEdit); got != "Edycja" {
		t.Errorf("pl permission edit = %q", got)
	}
	if got := en.SharePermissionLabel(model.SharePermissionView); got != "View" {
		t.Errorf("en permission view = %q", got)
	}
	if got := en.SharePermissionLabel(model.SharePermissionEdit); got != "Edit" {
		t.Errorf("en permission edit = %q", got)
	}
}
