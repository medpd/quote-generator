package server

import (
	"html/template"
	"testing"
)

func TestTemplateFuncsAdd(t *testing.T) {
	funcs := templateFuncs()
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
	funcs := templateFuncs()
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
	funcs := templateFuncs()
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

func TestTemplateFuncsDefault(t *testing.T) {
	funcs := templateFuncs()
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

func TestTemplateFuncsFormatPercent(t *testing.T) {
	funcs := templateFuncs()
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

func TestTemplateFuncsSafeHTTPURLAndLinkLabel(t *testing.T) {
	funcs := templateFuncs()
	safeURL := funcs["safeHTTPURL"].(func(string) string)
	label := funcs["linkLabel"].(func(string) string)

	if got := safeURL("javascript:alert(1)"); got != "" {
		t.Errorf("safeHTTPURL(javascript) = %q, want empty", got)
	}
	if got := safeURL("www.x-kom.pl/p/123"); got != "https://www.x-kom.pl/p/123" {
		t.Errorf("safeHTTPURL(bare) = %q", got)
	}
	if got := label("https://www.x-kom.pl/p/123?utm=1"); got != "x-kom.pl/p/123" {
		t.Errorf("linkLabel = %q", got)
	}
}

func TestTemplateFuncsDict(t *testing.T) {
	funcs := templateFuncs()
	dict := funcs["dict"].(func(...any) (map[string]any, error))

	m, err := dict("a", 1, "b", "two")
	if err != nil {
		t.Fatalf("dict returned unexpected error: %v", err)
	}
	if m["a"] != 1 || m["b"] != "two" {
		t.Errorf("dict = %#v, want map[a:1 b:two]", m)
	}

	empty, err := dict()
	if err != nil || len(empty) != 0 {
		t.Errorf("dict() = (%#v, %v), want (empty map, nil)", empty, err)
	}

	if _, err := dict("odd"); err == nil {
		t.Error("expected error for odd argument count")
	}
	if _, err := dict(123, "val"); err == nil {
		t.Error("expected error for non-string key")
	}
}
