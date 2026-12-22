package model

import (
	"context"
	"log/slog"
	"os"
	"testing"
)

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
			got, err := ParsePrice(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParsePrice(%q) err = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && !approxEqual(got, tt.want) {
				t.Errorf("ParsePrice(%q) = %f, want %f", tt.in, got, tt.want)
			}
		})
	}
}

func TestDBRecordsToDisplayRecords(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	dbRecords := []DBRecord{
		{ID: 1, Name: "Item A", Value: "100.00", Quantity: 2, Markup: "10.00"},
		{ID: 2, Name: "Item B", Value: "50.00", Quantity: 1, Markup: "0.00"},
	}
	records, totals := DBRecordsToDisplayRecords(context.Background(), logger, dbRecords, DefaultVATRate)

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

func TestDBRecordsToDisplayRecords_Empty(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	records, totals := DBRecordsToDisplayRecords(context.Background(), logger, nil, DefaultVATRate)
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
	if totals.SumTotalValue != 0 {
		t.Errorf("expected zero totals, got %+v", totals)
	}
}

func TestDBRecordsToDisplayRecords_InvalidValues(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	dbRecords := []DBRecord{
		{ID: 1, Name: "Bad", Value: "notanumber", Quantity: 1, Markup: "alsoBad"},
	}
	records, totals := DBRecordsToDisplayRecords(context.Background(), logger, dbRecords, DefaultVATRate)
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

func TestDBRecordsToDisplayRecords_ExactGroszeTotals(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	dbRecords := []DBRecord{
		{ID: 1, Name: "A", Value: "33.33", Quantity: 1, Markup: "10.00"},
		{ID: 2, Name: "B", Value: "33.33", Quantity: 1, Markup: "10.00"},
		{ID: 3, Name: "C", Value: "33.33", Quantity: 1, Markup: "10.00"},
	}

	records, totals := DBRecordsToDisplayRecords(context.Background(), logger, dbRecords, DefaultVATRate)

	var sumLinesG int64
	for _, r := range records {
		sumLinesG += ToGrosze(r.LineTotalValueWithMarkup())
	}
	if sumLinesG != ToGrosze(totals.SumTotalValueWithMarkup) {
		t.Errorf("displayed line sum (%d gr) != SumTotalValueWithMarkup (%d gr)", sumLinesG, ToGrosze(totals.SumTotalValueWithMarkup))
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
			got, err := ParseVATRate(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseVATRate(%q) err=%v, wantErr=%v", tt.in, err, tt.wantErr)
			}
			if !tt.wantErr && !approxEqual(got, tt.want) {
				t.Errorf("ParseVATRate(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestDBRecordsToDisplayRecords_CustomVAT(t *testing.T) {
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
			recs, totals := DBRecordsToDisplayRecords(context.Background(), logger, dbRecords, tt.vatRate)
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
