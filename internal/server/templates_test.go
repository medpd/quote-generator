package server

import (
	"html/template"
	"testing"
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

func TestTemplateFuncsAdd(t *testing.T) {
	funcs := templateFuncs(testLocation())
	add := funcs["add"].(func(int, int) int)
	tests := []struct{ a, b, want int }{
		{1, 2, 3},
		{0, 0, 0},
		{-1, 1, 0},
		{100, -50, 50},
	}
	for _, tt := range tests {
		if got := add(tt.a, tt.b); got != tt.want {
			t.Errorf("add(%d, %d) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestTemplateFuncsMul(t *testing.T) {
	funcs := templateFuncs(testLocation())
	mul := funcs["mul"].(func(float64, float64) float64)
	tests := []struct{ a, b, want float64 }{
		{2, 3, 6},
		{0, 100, 0},
		{-1, 5, -5},
		{1.5, 2, 3},
	}
	for _, tt := range tests {
		if got := mul(tt.a, tt.b); !approxEqual(got, tt.want) {
			t.Errorf("mul(%f, %f) = %f, want %f", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestTemplateFuncsNl2br(t *testing.T) {
	funcs := templateFuncs(testLocation())
	nl2br := funcs["nl2br"].(func(any) template.HTML)

	got := nl2br("line1\nline2")
	want := template.HTML("line1<br>line2")
	if got != want {
		t.Errorf("nl2br() = %q, want %q", got, want)
	}

	got2 := nl2br("no newlines")
	if got2 != "no newlines" {
		t.Errorf("nl2br() without newlines = %q, want %q", got2, "no newlines")
	}

	got3 := nl2br("<script>alert('x')</script>\nmore")
	if got3 != "&lt;script&gt;alert(&#39;x&#39;)&lt;/script&gt;<br>more" {
		t.Errorf("nl2br() did not escape HTML: %q", got3)
	}

	if gotNil := nl2br(nil); gotNil != "" {
		t.Errorf("nl2br(nil) = %q, want empty", gotNil)
	}
	if gotCRLF := nl2br("a\r\nb"); gotCRLF != "a<br>b" {
		t.Errorf("nl2br(CRLF) = %q, want %q", gotCRLF, "a<br>b")
	}
}

func TestTemplateFuncsActivityLabel(t *testing.T) {
	funcs := templateFuncs(testLocation())
	activityLabel := funcs["activityLabel"].(func(string) string)

	tests := []struct{ action, want string }{
		{model.ActionAdd, "Dodano"},
		{model.ActionEdit, "Zmieniono"},
		{model.ActionDelete, "Usunięto"},
		{model.ActionClear, "Wyczyszczono szkic"},
		{model.ActionSaveQuote, "Zapisano ofertę"},
		{model.ActionLoadQuote, "Wczytano ofertę"},
		{"unknown_action", "unknown_action"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := activityLabel(tt.action); got != tt.want {
			t.Errorf("activityLabel(%q) = %q, want %q", tt.action, got, tt.want)
		}
	}
}

func TestTemplateFuncsFormatTime(t *testing.T) {
	funcs := templateFuncs(testLocation())
	formatTime := funcs["formatTime"].(func(time.Time) string)

	loc, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Skip("cannot load Warsaw location")
	}

	// A known time: 2024-03-15 14:30:00 UTC
	utc := time.Date(2024, 3, 15, 14, 30, 0, 0, time.UTC)
	got := formatTime(utc)
	want := "15.03.2024 15:30" // UTC+1 in March (before DST switch on last Sunday of March)
	// Actually DST starts last Sunday of March. 2024-03-31 is the switch.
	// March 15 is still CET (UTC+1).
	locTime := utc.In(loc)
	expectedFromLoc := locTime.Format("02.01.2006 15:04")
	if got != expectedFromLoc {
		t.Errorf("formatTime() = %q, want %q (based on location %s)", got, expectedFromLoc, locTime)
	}
	_ = want

	// Test with a DST time (July = CEST = UTC+2)
	july := time.Date(2024, 7, 15, 14, 30, 0, 0, time.UTC)
	got2 := formatTime(july)
	locTime2 := july.In(loc)
	want2 := locTime2.Format("02.01.2006 15:04")
	if got2 != want2 {
		t.Errorf("formatTime(DST) = %q, want %q", got2, want2)
	}
}

func TestTemplateFuncsDefault(t *testing.T) {
	funcs := templateFuncs(testLocation())
	d := funcs["default"].(func(any, any) any)

	if got := d("fallback", ""); got != "fallback" {
		t.Errorf("default('fallback', '') = %v, want 'fallback'", got)
	}
	if got := d("fallback", "actual"); got != "actual" {
		t.Errorf("default('fallback', 'actual') = %v, want 'actual'", got)
	}
	if got := d("fallback", "0"); got != "fallback" {
		t.Errorf("default('fallback', '0') = %v, want 'fallback'", got)
	}
	if got := d("fallback", nil); got != "fallback" {
		t.Errorf("default('fallback', nil) = %v, want 'fallback'", got)
	}
}

func TestTemplateFuncsStatusLabel(t *testing.T) {
	funcs := templateFuncs(testLocation())
	statusLabel := funcs["statusLabel"].(func(string) string)

	tests := []struct{ in, want string }{
		{model.QuoteStatusActive, "Aktywna"},
		{model.QuoteStatusWon, "Wygrana"},
		{model.QuoteStatusArchived, "Zarchiwizowana"},
		{"", "Aktywna"},
		{"unknown", "Aktywna"},
	}
	for _, tt := range tests {
		if got := statusLabel(tt.in); got != tt.want {
			t.Errorf("statusLabel(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTemplateFuncsFormatPercent(t *testing.T) {
	funcs := templateFuncs(testLocation())
	fp := funcs["formatPercent"].(func(float64) string)

	tests := []struct {
		in   float64
		want string
	}{
		{23.0, "23"},
		{8.0, "8"},
		{5.0, "5"},
		{0.0, "0"},
		{7.5, "7.5"},
		{7.25, "7.25"},
		{100.0, "100"},
	}
	for _, tt := range tests {
		if got := fp(tt.in); got != tt.want {
			t.Errorf("formatPercent(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
