package exporter

import (
	"bytes"
	"context"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/importer"
	"github.com/medpd/quote-generator/internal/model"
)

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}

func sampleQuoteDoc(loc *i18n.Localizer, quoteName string, vatRate float64, items []model.DBRecord) QuoteDocument {
	displayItems, totals := model.DBRecordsToDisplayRecords(context.Background(), slog.New(slog.DiscardHandler), items, vatRate)
	return QuoteDocument{
		Localizer: loc,
		Quote: &model.Quote{
			ID:                42,
			UserID:            1,
			Name:              quoteName,
			QuoteNumber:       "20261225-1-000042",
			Status:            model.QuoteStatusActive,
			Version:           2,
			VATRate:           vatRate,
			CreatedAt:         time.Date(2026, 12, 25, 10, 30, 0, 0, time.UTC),
			ClientCompanyName: "Klient Sp. z o.o.",
			ClientVatID:       "123-456-78-90",
			ClientContactName: "Jan Kowalski",
			ClientEmail:       "jan@klient.example",
			ClientPhone:       "+48 500 600 700",
			ClientAddress:     "ul. Przykładowa 1\n00-001 Warszawa",
			TotalValue:        totals.SumTotalValueWithMarkup,
			TotalValueWithVAT: totals.SumTotalValueWithVAT,
			TotalMarkup:       totals.SumTotalMarkup,
		},
		Items:      displayItems,
		Totals:     totals,
		VATRatePct: vatRate,
		Seller: SellerInfo{
			Name:           "Dostawca S.A.",
			Address:        "ul. Firmowa 10\n30-001 Kraków",
			Email:          "biuro@dostawca.example",
			Phone:          "+48 123 456 789",
			VatID:          "987-654-32-10",
			PaymentDetails: "Przelew 14 dni",
			Footer:         "Dziękujemy za współpracę.",
		},
		ExportedAt: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC),
	}
}

func TestRenderQuoteExcel_RoundTripWithImporter(t *testing.T) {
	items := []model.DBRecord{
		{
			ID:          1,
			Name:        "Serwer Rack 2U",
			Description: "2x Xeon Silver\n64 GB RAM\n2x 960 GB SSD NVMe",
			Value:       "12345.67",
			Quantity:    2,
			Markup:      "12.50",
			Gwarancja:   "36 mies.",
			Link:        "https://www.x-kom.pl/p/123",
			Comments:    "Notatka wewnętrzna | Dostawca A",
		},
		{
			ID:          2,
			Name:        "=SUM(1,2)",
			Description: "Opis z linią\ndrugą",
			Value:       "99.95",
			Quantity:    3,
			Markup:      "7.25",
			Gwarancja:   "24 mies.",
			Link:        "",
			Comments:    "+Promo specjalne",
		},
	}

	cases := []struct {
		name          string
		lang          string
		quoteName     string
		vatRate       float64
		wantItemSheet string
		wantSumSheet  string
	}{
		{"polish 8% vat with header-like title", "pl", "Cena netto", 8.0, "Oferta", "Podsumowanie"},
		{"english 0% vat with header-like title", "en", "Net price", 0.0, "Quote", "Summary"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loc := i18n.Default().Localizer(tc.lang, time.UTC)
			doc := sampleQuoteDoc(loc, tc.quoteName, tc.vatRate, items)

			data, err := RenderQuoteExcel(doc)
			if err != nil {
				t.Fatalf("RenderQuoteExcel(%s): %v", tc.lang, err)
			}

			preview, err := importer.ParseWorkbookForLocale(data, "export.xlsx", tc.vatRate, loc)
			if err != nil {
				t.Fatalf("ParseWorkbookForLocale(%s): %v", tc.lang, err)
			}
			if preview.DefaultSheet != tc.wantItemSheet {
				t.Errorf("DefaultSheet = %q, want %q", preview.DefaultSheet, tc.wantItemSheet)
			}
			if len(preview.Sheets) != 2 {
				t.Fatalf("len(Sheets) = %d, want 2", len(preview.Sheets))
			}

			spItems := preview.Sheets[0]
			if spItems.Name != tc.wantItemSheet || spItems.Layout != "table" {
				t.Fatalf("sheet 0 = (%q, %q), want (%q, table)", spItems.Name, spItems.Layout, tc.wantItemSheet)
			}
			if len(spItems.Skipped) != 0 {
				t.Errorf("expected 0 skipped rows, got %+v", spItems.Skipped)
			}
			if len(spItems.Items) != len(items) {
				t.Fatalf("len(Items) = %d, want %d", len(spItems.Items), len(items))
			}

			for i, want := range doc.Items {
				got := spItems.Items[i]
				if got.Name != want.Name {
					t.Errorf("item[%d].Name = %q, want %q", i, got.Name, want.Name)
				}
				if got.Description != want.Description {
					t.Errorf("item[%d].Description = %q, want %q", i, got.Description, want.Description)
				}
				if !approxEqual(got.ValueNet, want.Value) {
					t.Errorf("item[%d].ValueNet = %.4f, want %.4f", i, got.ValueNet, want.Value)
				}
				if got.Quantity != want.Quantity {
					t.Errorf("item[%d].Quantity = %d, want %d", i, got.Quantity, want.Quantity)
				}
				if !approxEqual(got.Markup, want.Markup) {
					t.Errorf("item[%d].Markup = %.4f, want %.4f", i, got.Markup, want.Markup)
				}
				if got.Gwarancja != want.Gwarancja {
					t.Errorf("item[%d].Gwarancja = %q, want %q", i, got.Gwarancja, want.Gwarancja)
				}
				if got.Link != want.Link {
					t.Errorf("item[%d].Link = %q, want %q", i, got.Link, want.Link)
				}
				if got.Comments != want.Comments {
					t.Errorf("item[%d].Comments = %q, want %q", i, got.Comments, want.Comments)
				}
			}

			spSummary := preview.Sheets[1]
			if spSummary.Name != tc.wantSumSheet || spSummary.Layout != "none" || spSummary.ItemCount != 0 {
				t.Errorf("summary sheet = (%q, layout=%q, count=%d), want (%q, none, 0)",
					spSummary.Name, spSummary.Layout, spSummary.ItemCount, tc.wantSumSheet)
			}
		})
	}
}

func TestRenderQuoteExcel_FormulasAndTotals(t *testing.T) {
	// Include values where per-line gross rounding differs by 0.01 from invoice-level VAT rounding:
	// 3 lines of 10.02 net @ 23% VAT:
	//   per-line gross = ROUND(10.02 * 1.23, 2) = 12.32 (sum = 36.96)
	//   invoice-level = 30.06 + ROUND(30.06 * 0.23, 2) = 30.06 + 6.91 = 36.97
	items := []model.DBRecord{
		{ID: 1, Name: "Item A", Value: "10.02", Quantity: 1, Markup: "0.00", Link: "https://example.com/a"},
		{ID: 2, Name: "Item B", Value: "10.02", Quantity: 1, Markup: "0.00", Link: "javascript:alert(1)"},
		{ID: 3, Name: "Item C", Value: "10.02", Quantity: 1, Markup: "0.00", Link: ""},
		{ID: 4, Name: "Item D", Value: "123.45", Quantity: 3, Markup: "15.50", Link: "www.x-kom.pl/p/456"},
	}

	loc := i18n.Default().Localizer("pl", time.UTC)
	doc := sampleQuoteDoc(loc, "Test Rounding", 23.0, items)

	data, err := RenderQuoteExcel(doc)
	if err != nil {
		t.Fatalf("RenderQuoteExcel: %v", err)
	}

	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer func() { _ = f.Close() }()

	calcProps, err := f.GetCalcProps()
	if err != nil {
		t.Fatalf("GetCalcProps: %v", err)
	}
	if calcProps.FullCalcOnLoad == nil || !*calcProps.FullCalcOnLoad {
		t.Errorf("expected FullCalcOnLoad = true, got %+v", calcProps.FullCalcOnLoad)
	}

	itemsSheet := loc.T("import.template_sheet")
	summarySheet := loc.T("export_excel.summary_sheet")

	parseNum := func(sheet, cell string) float64 {
		t.Helper()
		val, err := f.CalcCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		if err != nil {
			t.Fatalf("CalcCellValue(%s!%s): %v", sheet, cell, err)
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil {
			t.Fatalf("ParseFloat(%s!%s=%q): %v", sheet, cell, val, err)
		}
		return v
	}

	// Verify row-level formulas match DisplayRecord calculations.
	for i, it := range doc.Items {
		r := i + 2
		if got := parseNum(itemsSheet, "E"+strconv.Itoa(r)); !approxEqual(got, it.UnitBaseValueWithVAT()) {
			t.Errorf("row %d E (base gross) = %.2f, want %.2f", r, got, it.UnitBaseValueWithVAT())
		}
		if got := parseNum(itemsSheet, "H"+strconv.Itoa(r)); !approxEqual(got, it.UnitValueWithMarkup()) {
			t.Errorf("row %d H (client unit net) = %.2f, want %.2f", r, got, it.UnitValueWithMarkup())
		}
		if got := parseNum(itemsSheet, "I"+strconv.Itoa(r)); !approxEqual(got, it.UnitValueWithVAT()) {
			t.Errorf("row %d I (client unit gross) = %.2f, want %.2f", r, got, it.UnitValueWithVAT())
		}
		if got := parseNum(itemsSheet, "J"+strconv.Itoa(r)); !approxEqual(got, it.LineTotalValueWithMarkup()) {
			t.Errorf("row %d J (line net) = %.2f, want %.2f", r, got, it.LineTotalValueWithMarkup())
		}
		if got := parseNum(itemsSheet, "K"+strconv.Itoa(r)); !approxEqual(got, it.LineTotalValueWithVAT()) {
			t.Errorf("row %d K (line gross) = %.2f, want %.2f", r, got, it.LineTotalValueWithVAT())
		}
	}

	// Verify Sheet 1 totals row (row 6).
	if got := parseNum(itemsSheet, "F6"); !approxEqual(got, 6) {
		t.Errorf("items F6 (total qty) = %.2f, want 6", got)
	}
	if got := parseNum(itemsSheet, "J6"); !approxEqual(got, doc.Totals.SumTotalValueWithMarkup) {
		t.Errorf("items J6 (total net) = %.2f, want %.2f", got, doc.Totals.SumTotalValueWithMarkup)
	}
	if got := parseNum(itemsSheet, "K6"); !approxEqual(got, doc.Totals.SumTotalValueWithVAT) {
		t.Errorf("items K6 (total gross) = %.2f, want %.2f", got, doc.Totals.SumTotalValueWithVAT)
	}

	// Verify Sheet 2 financial summary formulas.
	if got := parseNum(summarySheet, "B13"); !approxEqual(got, float64(len(items))) {
		t.Errorf("summary B13 (item count) = %.2f, want %d", got, len(items))
	}
	if got := parseNum(summarySheet, "B14"); !approxEqual(got, doc.Totals.SumTotalValue) {
		t.Errorf("summary B14 (base net) = %.2f, want %.2f", got, doc.Totals.SumTotalValue)
	}
	if got := parseNum(summarySheet, "B15"); !approxEqual(got, doc.Totals.SumTotalMarkup) {
		t.Errorf("summary B15 (total markup) = %.2f, want %.2f", got, doc.Totals.SumTotalMarkup)
	}
	if got := parseNum(summarySheet, "B16"); !approxEqual(got, doc.Totals.SumTotalValueWithMarkup) {
		t.Errorf("summary B16 (net with markup) = %.2f, want %.2f", got, doc.Totals.SumTotalValueWithMarkup)
	}
	if got := parseNum(summarySheet, "B17"); !approxEqual(got, doc.Totals.SumVAT) {
		t.Errorf("summary B17 (VAT) = %.2f, want %.2f", got, doc.Totals.SumVAT)
	}
	if got := parseNum(summarySheet, "B18"); !approxEqual(got, doc.Totals.SumTotalValueWithVAT) {
		t.Errorf("summary B18 (gross total) = %.2f, want %.2f", got, doc.Totals.SumTotalValueWithVAT)
	}

	// Verify hyperlinks: valid URLs linked, invalid/empty not linked.
	if has, target, err := f.GetCellHyperLink(itemsSheet, "M2"); err != nil || !has || target != "https://example.com/a" {
		t.Errorf("M2 hyperlink = (%v, %q, %v), want (true, https://example.com/a, nil)", has, target, err)
	}
	if has, _, err := f.GetCellHyperLink(itemsSheet, "M3"); err != nil || has {
		t.Errorf("M3 javascript URL must not have hyperlink, got (%v, %v)", has, err)
	}
	if has, _, err := f.GetCellHyperLink(itemsSheet, "M4"); err != nil || has {
		t.Errorf("M4 empty URL must not have hyperlink, got (%v, %v)", has, err)
	}
	if has, target, err := f.GetCellHyperLink(itemsSheet, "M5"); err != nil || !has || target != "https://www.x-kom.pl/p/456" {
		t.Errorf("M5 bare domain hyperlink = (%v, %q, %v), want (true, https://www.x-kom.pl/p/456, nil)", has, target, err)
	}
}

func TestRenderQuoteExcel_EmptyItemsAndNilQuote(t *testing.T) {
	loc := i18n.Default().Localizer("pl", time.UTC)
	doc := QuoteDocument{
		Localizer:  loc,
		Quote:      nil,
		Items:      nil,
		VATRatePct: 23.0,
	}

	data, err := RenderQuoteExcel(doc)
	if err != nil {
		t.Fatalf("RenderQuoteExcel(empty/nil): %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer func() { _ = f.Close() }()

	if v, err := f.GetCellValue("Podsumowanie", "B13"); err != nil || v != "0" {
		t.Errorf("expected B13 = 0, got (%q, %v)", v, err)
	}
	if v, err := f.GetCellValue("Podsumowanie", "B18"); err != nil || v == "" {
		t.Errorf("expected B18 numeric zero, got (%q, %v)", v, err)
	}
	// Sheet 1 row 2 must be empty (no bogus totals row).
	if v, err := f.GetCellValue("Oferta", "B2"); err != nil || v != "" {
		t.Errorf("expected Oferta!B2 empty for zero items, got (%q, %v)", v, err)
	}
}

func TestBuildFilenameAndContentDisposition(t *testing.T) {
	plLoc := i18n.Default().Localizer("pl", time.UTC)
	enLoc := i18n.Default().Localizer("en", time.UTC)

	tests := []struct {
		name string
		doc  QuoteDocument
		want string
	}{
		{
			name: "PL with quote number",
			doc:  QuoteDocument{Localizer: plLoc, Quote: &model.Quote{ID: 5, QuoteNumber: "20261225-1-000005"}},
			want: "Oferta_20261225-1-000005.xlsx",
		},
		{
			name: "EN with version suffix",
			doc:  QuoteDocument{Localizer: enLoc, Quote: &model.Quote{ID: 5, QuoteNumber: "Q/2026:1"}, RequestedVersion: 3},
			want: "Quote_Q_2026_1_v3.xlsx",
		},
		{
			name: "fallback to ID",
			doc:  QuoteDocument{Localizer: plLoc, Quote: &model.Quote{ID: 77}},
			want: "Oferta_77.xlsx",
		},
		{
			name: "nil quote",
			doc:  QuoteDocument{Localizer: enLoc},
			want: "Quote_quote.xlsx",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := BuildFilename(tc.doc); got != tc.want {
				t.Errorf("BuildFilename = %q, want %q", got, tc.want)
			}
		})
	}

	cd := ContentDisposition("Oferta_Żółć 1/2.xlsx")
	if !strings.HasPrefix(cd, `attachment; filename="Oferta_Zolc_1_2.xlsx"; filename*=UTF-8''Oferta_`) {
		t.Errorf("unexpected Content-Disposition: %q", cd)
	}
	if !strings.Contains(cd, "%C5%BB%C3%B3%C5%82%C4%87") {
		t.Errorf("expected RFC 5987 UTF-8 encoding in Content-Disposition: %q", cd)
	}
}
