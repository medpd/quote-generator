package model

import (
	"math"
	"testing"
)

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestUnitValueWithMarkup(t *testing.T) {
	tests := []struct {
		name   string
		value  float64
		markup float64
		want   float64
	}{
		{"zero markup", 100, 0, 100},
		{"25% markup", 100, 25, 125},
		{"10% markup", 200, 10, 220},
		{"100% markup", 50, 100, 100},
		{"zero value", 0, 50, 0},
		{"fractional rounded to grosze", 33.33, 10, 36.66},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dr := &DisplayRecord{Value: tt.value, Markup: tt.markup}
			got := dr.UnitValueWithMarkup()
			if !approxEqual(got, tt.want) {
				t.Errorf("UnitValueWithMarkup() = %f, want %f", got, tt.want)
			}
		})
	}
}

func TestLineMarkupAmount(t *testing.T) {
	tests := []struct {
		name     string
		value    float64
		markup   float64
		quantity int
		want     float64
	}{
		{"no markup", 100, 0, 5, 0},
		{"25% on qty 4", 100, 25, 4, 100},
		{"10% on qty 10", 50, 10, 10, 50},
		{"zero quantity", 100, 25, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dr := &DisplayRecord{Value: tt.value, Markup: tt.markup, Quantity: tt.quantity}
			got := dr.LineMarkupAmount()
			if !approxEqual(got, tt.want) {
				t.Errorf("LineMarkupAmount() = %f, want %f", got, tt.want)
			}
		})
	}
}

func TestUnitValueWithVAT(t *testing.T) {
	dr := &DisplayRecord{Value: 100, Markup: 0, VATRate: DefaultVATRate}
	got := dr.UnitValueWithVAT()
	want := 100.0 * (1 + DefaultVATRate/100.0)
	if !approxEqual(got, want) {
		t.Errorf("UnitValueWithVAT() = %f, want %f", got, want)
	}

	dr2 := &DisplayRecord{Value: 100, Markup: 25, VATRate: DefaultVATRate}
	got2 := dr2.UnitValueWithVAT()
	want2 := 125.0 * (1 + DefaultVATRate/100.0)
	if !approxEqual(got2, want2) {
		t.Errorf("UnitValueWithVAT() with markup = %f, want %f", got2, want2)
	}
}

func TestLineTotalValue(t *testing.T) {
	tests := []struct {
		name     string
		value    float64
		quantity int
		want     float64
	}{
		{"basic", 100, 5, 500},
		{"qty 1", 42.5, 1, 42.5},
		{"zero qty", 100, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dr := &DisplayRecord{Value: tt.value, Quantity: tt.quantity}
			if got := dr.LineTotalValue(); !approxEqual(got, tt.want) {
				t.Errorf("LineTotalValue() = %f, want %f", got, tt.want)
			}
		})
	}
}

func TestLineTotalValueWithMarkup(t *testing.T) {
	dr := &DisplayRecord{Value: 100, Markup: 20, Quantity: 3}
	got := dr.LineTotalValueWithMarkup()
	want := 120.0 * 3
	if !approxEqual(got, want) {
		t.Errorf("LineTotalValueWithMarkup() = %f, want %f", got, want)
	}
}

func TestLineTotalValueWithVAT(t *testing.T) {
	dr := &DisplayRecord{Value: 100, Markup: 20, Quantity: 3, VATRate: DefaultVATRate}
	got := dr.LineTotalValueWithVAT()
	want := 120.0 * 3 * (1 + DefaultVATRate/100.0)
	if !approxEqual(got, want) {
		t.Errorf("LineTotalValueWithVAT() = %f, want %f", got, want)
	}
}

func TestDisplayRecord_CustomVATRates(t *testing.T) {
	tests := []struct {
		name          string
		vatRate       float64
		wantUnitBase  float64
		wantUnitGross float64
		wantLineGross float64
	}{
		{"0% VAT", 0, 100.00, 110.00, 220.00},
		{"5% VAT", 5, 105.00, 115.50, 231.00},
		{"8% VAT", 8, 108.00, 118.80, 237.60},
		{"7.5% VAT", 7.5, 107.50, 118.25, 236.50},
		{"23% VAT", 23, 123.00, 135.30, 270.60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dr := &DisplayRecord{Value: 100, Markup: 10, Quantity: 2, VATRate: tt.vatRate}
			if got := dr.UnitBaseValueWithVAT(); !approxEqual(got, tt.wantUnitBase) {
				t.Errorf("UnitBaseValueWithVAT() = %.2f, want %.2f", got, tt.wantUnitBase)
			}
			if got := dr.UnitValueWithVAT(); !approxEqual(got, tt.wantUnitGross) {
				t.Errorf("UnitValueWithVAT() = %.2f, want %.2f", got, tt.wantUnitGross)
			}
			if got := dr.LineTotalValueWithVAT(); !approxEqual(got, tt.wantLineGross) {
				t.Errorf("LineTotalValueWithVAT() = %.2f, want %.2f", got, tt.wantLineGross)
			}
		})
	}
}

func TestFinancialPrecision_NoPennyDiscrepancy(t *testing.T) {
	// 33.33 * 1.10 = 36.663 -> 36.66 per unit.
	// Three separate lines of qty 1 must sum to 3 * 36.66 = 109.98 (not 109.99).
	dr := &DisplayRecord{Value: 33.33, Markup: 10, Quantity: 1}
	if !approxEqual(dr.UnitValueWithMarkup(), 36.66) {
		t.Fatalf("UnitValueWithMarkup() = %.4f, want 36.66", dr.UnitValueWithMarkup())
	}
	if !approxEqual(dr.LineTotalValueWithMarkup(), 36.66) {
		t.Fatalf("LineTotalValueWithMarkup() = %.4f, want 36.66", dr.LineTotalValueWithMarkup())
	}
	if !approxEqual(dr.LineTotalValue()+dr.LineMarkupAmount(), dr.LineTotalValueWithMarkup()) {
		t.Errorf("line invariant broken: %.2f + %.2f != %.2f", dr.LineTotalValue(), dr.LineMarkupAmount(), dr.LineTotalValueWithMarkup())
	}
}

func TestIsValidSharePermission(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"view", true},
		{"edit", true},
		{"", false},
		{"owner", false},
		{"VIEW", false},
	}
	for _, tt := range tests {
		if got := IsValidSharePermission(tt.in); got != tt.want {
			t.Errorf("IsValidSharePermission(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
