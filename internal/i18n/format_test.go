package i18n

import (
	"testing"
	"time"
)

func TestPolishFormatting_AlinguaRules(t *testing.T) {
	warsaw, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Skip("cannot load Europe/Warsaw")
	}
	pl := Default().Localizer("pl", warsaw)

	// Per Alingua.pl: comma decimal, NBSP thousands separator only for >4 integer digits (min 5 digits).
	intTests := []struct {
		in   int
		want string
	}{
		{0, "0"},
		{123, "123"},
		{1500, "1500"},
		{9999, "9999"},
		{10000, "10\u00a0000"},
		{12500, "12\u00a0500"},
		{450892500, "450\u00a0892\u00a0500"},
		{-1500, "-1500"},
		{-12500, "-12\u00a0500"},
	}
	for _, tt := range intTests {
		if got := pl.Int(tt.in); got != tt.want {
			t.Errorf("pl.Int(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}

	numTests := []struct {
		in        float64
		wantNum   string
		wantInput string
		wantMoney string
	}{
		{0, "0,00", "0,00", "0,00\u00a0PLN"},
		{0.01, "0,01", "0,01", "0,01\u00a0PLN"},
		{-0.001, "0,00", "0,00", "0,00\u00a0PLN"},
		{123, "123,00", "123,00", "123,00\u00a0PLN"},
		{1500, "1500,00", "1500,00", "1500,00\u00a0PLN"},
		{9999.99, "9999,99", "9999,99", "9999,99\u00a0PLN"},
		{10000, "10\u00a0000,00", "10000,00", "10\u00a0000,00\u00a0PLN"},
		{12500.5, "12\u00a0500,50", "12500,50", "12\u00a0500,50\u00a0PLN"},
		{450892500, "450\u00a0892\u00a0500,00", "450892500,00", "450\u00a0892\u00a0500,00\u00a0PLN"},
		{-1500.25, "-1500,25", "-1500,25", "-1500,25\u00a0PLN"},
		{-12500.5, "-12\u00a0500,50", "-12500,50", "-12\u00a0500,50\u00a0PLN"},
	}
	for _, tt := range numTests {
		if got := pl.Number(tt.in); got != tt.wantNum {
			t.Errorf("pl.Number(%v) = %q, want %q", tt.in, got, tt.wantNum)
		}
		if got := pl.InputNumber(tt.in); got != tt.wantInput {
			t.Errorf("pl.InputNumber(%v) = %q, want %q", tt.in, got, tt.wantInput)
		}
		if got := pl.Money(tt.in); got != tt.wantMoney {
			t.Errorf("pl.Money(%v) = %q, want %q", tt.in, got, tt.wantMoney)
		}
	}

	pctTests := []struct {
		in        float64
		wantVal   string
		wantPct   string
		wantFixed string
	}{
		{0, "0", "0%", "0,00%"},
		{23, "23", "23%", "23,00%"},
		{7.5, "7,5", "7,5%", "7,50%"},
		{7.25, "7,25", "7,25%", "7,25%"},
		{10, "10", "10%", "10,00%"},
		{100, "100", "100%", "100,00%"},
	}
	for _, tt := range pctTests {
		if got := pl.PercentValue(tt.in); got != tt.wantVal {
			t.Errorf("pl.PercentValue(%v) = %q, want %q", tt.in, got, tt.wantVal)
		}
		if got := pl.Percent(tt.in); got != tt.wantPct {
			t.Errorf("pl.Percent(%v) = %q, want %q", tt.in, got, tt.wantPct)
		}
		if got := pl.PercentFixed(tt.in); got != tt.wantFixed {
			t.Errorf("pl.PercentFixed(%v) = %q, want %q", tt.in, got, tt.wantFixed)
		}
	}

	ts := time.Date(2024, 3, 15, 7, 30, 0, 0, time.UTC) // 08:30 CET
	if got := pl.Date(ts); got != "15.03.2024" {
		t.Errorf("pl.Date = %q, want 15.03.2024", got)
	}
	if got := pl.DateTime(ts); got != "15.03.2024 08:30" {
		t.Errorf("pl.DateTime = %q, want 15.03.2024 08:30", got)
	}
}

func TestEnglishFormatting(t *testing.T) {
	warsaw, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Skip("cannot load Europe/Warsaw")
	}
	en := Default().Localizer("en", warsaw)

	intTests := []struct {
		in   int
		want string
	}{
		{0, "0"},
		{123, "123"},
		{1500, "1,500"},
		{9999, "9,999"},
		{10000, "10,000"},
		{450892500, "450,892,500"},
		{-1500, "-1,500"},
	}
	for _, tt := range intTests {
		if got := en.Int(tt.in); got != tt.want {
			t.Errorf("en.Int(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}

	numTests := []struct {
		in        float64
		wantNum   string
		wantInput string
		wantMoney string
	}{
		{0, "0.00", "0.00", "PLN\u00a00.00"},
		{0.01, "0.01", "0.01", "PLN\u00a00.01"},
		{-0.001, "0.00", "0.00", "PLN\u00a00.00"},
		{123, "123.00", "123.00", "PLN\u00a0123.00"},
		{1500, "1,500.00", "1500.00", "PLN\u00a01,500.00"},
		{9999.99, "9,999.99", "9999.99", "PLN\u00a09,999.99"},
		{10000, "10,000.00", "10000.00", "PLN\u00a010,000.00"},
		{12500.5, "12,500.50", "12500.50", "PLN\u00a012,500.50"},
		{450892500, "450,892,500.00", "450892500.00", "PLN\u00a0450,892,500.00"},
		{-1500.25, "-1,500.25", "-1500.25", "-PLN\u00a01,500.25"},
		{-12500.5, "-12,500.50", "-12500.50", "-PLN\u00a012,500.50"},
	}
	for _, tt := range numTests {
		if got := en.Number(tt.in); got != tt.wantNum {
			t.Errorf("en.Number(%v) = %q, want %q", tt.in, got, tt.wantNum)
		}
		if got := en.InputNumber(tt.in); got != tt.wantInput {
			t.Errorf("en.InputNumber(%v) = %q, want %q", tt.in, got, tt.wantInput)
		}
		if got := en.Money(tt.in); got != tt.wantMoney {
			t.Errorf("en.Money(%v) = %q, want %q", tt.in, got, tt.wantMoney)
		}
	}

	if got := en.PercentValue(7.5); got != "7.5" {
		t.Errorf("en.PercentValue(7.5) = %q, want 7.5", got)
	}
	if got := en.Percent(7.5); got != "7.5%" {
		t.Errorf("en.Percent(7.5) = %q, want 7.5%%", got)
	}
	if got := en.PercentFixed(10); got != "10.00%" {
		t.Errorf("en.PercentFixed(10) = %q, want 10.00%%", got)
	}

	ts := time.Date(2024, 3, 15, 7, 30, 0, 0, time.UTC)
	if got := en.Date(ts); got != "2024-03-15" {
		t.Errorf("en.Date = %q, want 2024-03-15", got)
	}
	if got := en.DateTime(ts); got != "2024-03-15 08:30" {
		t.Errorf("en.DateTime = %q, want 2024-03-15 08:30", got)
	}
}
