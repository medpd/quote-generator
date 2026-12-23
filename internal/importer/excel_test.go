package importer

import (
	"math"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/medpd/quote-generator/internal/i18n"
)

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestParseExcelWorkbook_MultiSheetKalkulatorWorkbook(t *testing.T) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	// Sheet 1: Kalkulator (multi-row header)
	_ = f.SetSheetName(f.GetSheetName(0), "Kalkulator")
	_ = f.SetCellValue("Kalkulator", "A2", "LP.")
	_ = f.SetCellValue("Kalkulator", "B2", "Rodzaj(lista)")
	_ = f.SetCellValue("Kalkulator", "C2", "Nazwa Towaru/usługi")
	_ = f.SetCellValue("Kalkulator", "D2", "Stan")
	_ = f.SetCellValue("Kalkulator", "E2", "Gwarancja")
	_ = f.SetCellValue("Kalkulator", "F2", "Link do oferty")
	_ = f.SetCellValue("Kalkulator", "G2", "Dla Nas")
	_ = f.SetCellValue("Kalkulator", "N2", "Dla Klienta")
	_ = f.SetCellValue("Kalkulator", "W2", "Zarobek")
	_ = f.SetCellValue("Kalkulator", "G3", "Cena Zakupu")
	_ = f.SetCellValue("Kalkulator", "K3", "Cena ustalona")
	for cell, val := range map[string]string{
		"G4": "Podaj netto", "H4": "Podaj brutto", "I4": "Netto", "J4": "Brutto",
		"K4": "Netto", "L4": "Brutto", "M4": "Marża", "N4": "Ilość",
		"O4": "Rabat", "P4": "Cena jdn. Netto", "Q4": "Cena jdn. Brutto",
		"R4": "Wartość netto", "S4": "Wartość Brutto", "U4": "Netto", "V4": "Brutto",
		"W4": "Marża",
	} {
		_ = f.SetCellValue("Kalkulator", cell, val)
	}
	pctStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 10})
	_ = f.SetCellValue("Kalkulator", "A5", "1.")
	_ = f.SetCellValue("Kalkulator", "B5", "Serwer")
	_ = f.SetCellValue("Kalkulator", "C5", "Serwer rack 2U Demo")
	_ = f.SetCellValue("Kalkulator", "G5", 10000.00)
	_ = f.SetCellValue("Kalkulator", "M5", 0.10)
	_ = f.SetCellStyle("Kalkulator", "M5", "M5", pctStyle)
	_ = f.SetCellValue("Kalkulator", "N5", 1)

	// Sheet 2 & 3: Client-facing summary tables with formula-zero warranty cell
	for _, sheetName := range []string{"Oferta skrócona", "Oferta dla klienta"} {
		_, _ = f.NewSheet(sheetName)
		_ = f.SetCellValue(sheetName, "A1", "LP.")
		_ = f.SetCellValue(sheetName, "B1", "Nazwa")
		_ = f.SetCellValue(sheetName, "C1", "Ilość")
		_ = f.SetCellValue(sheetName, "D1", "Cena jdn. netto")
		_ = f.SetCellValue(sheetName, "E1", "Gwarancja")
		_ = f.SetCellValue(sheetName, "A2", 1)
		_ = f.SetCellValue(sheetName, "B2", "Serwer rack 2U Demo")
		_ = f.SetCellValue(sheetName, "C2", 1)
		_ = f.SetCellValue(sheetName, "D2", 11000.00)
		_ = f.SetCellValue(sheetName, "E2", 0)
	}

	// Sheet 4: Dropdown lookup sheet -> 0 items
	_, _ = f.NewSheet("Dane")
	_ = f.SetCellValue("Dane", "A1", "Rodzaj")
	_ = f.SetCellValue("Dane", "A2", "Serwer")
	_ = f.SetCellValue("Dane", "A3", "Switch")

	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("WriteToBuffer: %v", err)
	}

	preview, err := ParseWorkbookForLocale(buf.Bytes(), "przykladowa-oferta.xlsx", 23.0, nil)
	if err != nil {
		t.Fatalf("ParseWorkbook failed: %v", err)
	}

	if preview.DefaultSheet != "Kalkulator" {
		t.Errorf("DefaultSheet = %q, want Kalkulator", preview.DefaultSheet)
	}
	if preview.SuggestedName != "przykladowa-oferta" {
		t.Errorf("SuggestedName = %q, want 'przykladowa-oferta'", preview.SuggestedName)
	}

	byName := make(map[string]SheetImportPreview)
	for _, s := range preview.Sheets {
		byName[s.Name] = s
	}

	// Sheet 1: Kalkulator must extract base net 10000.00 + 10% markup = 11000.00 net / 13530.00 gross
	kalk, ok := byName["Kalkulator"]
	if !ok {
		t.Fatalf("missing Kalkulator sheet in preview: %+v", preview.Sheets)
	}
	if kalk.Layout != "kalkulator" {
		t.Errorf("Kalkulator.Layout = %q, want kalkulator", kalk.Layout)
	}
	if len(kalk.Items) != 1 {
		t.Fatalf("Kalkulator items = %d, want 1 (items=%+v, skipped=%+v)", len(kalk.Items), kalk.Items, kalk.Skipped)
	}
	item := kalk.Items[0]
	if item.Name != "Serwer rack 2U Demo" {
		t.Errorf("Name = %q, want 'Serwer rack 2U Demo'", item.Name)
	}
	if !approxEqual(item.ValueNet, 10000.00) {
		t.Errorf("ValueNet = %.2f, want 10000.00", item.ValueNet)
	}
	if !approxEqual(item.Markup, 10.00) {
		t.Errorf("Markup = %.2f, want 10.00", item.Markup)
	}
	if item.Quantity != 1 {
		t.Errorf("Quantity = %d, want 1", item.Quantity)
	}
	if !approxEqual(item.LineTotalNet, 11000.00) {
		t.Errorf("LineTotalNet = %.2f, want 11000.00", item.LineTotalNet)
	}
	if !approxEqual(item.LineTotalGross, 13530.00) {
		t.Errorf("LineTotalGross = %.2f, want 13530.00", item.LineTotalGross)
	}
	if len(kalk.Skipped) != 0 {
		t.Errorf("expected 0 skipped rows on Kalkulator, got %+v", kalk.Skipped)
	}

	// Sheet 2 & 3: Oferta skrócona & Oferta dla klienta should also parse cleanly as "table" layout
	for _, sheetName := range []string{"Oferta skrócona", "Oferta dla klienta"} {
		sp, exists := byName[sheetName]
		if !exists {
			t.Errorf("missing sheet %q", sheetName)
			continue
		}
		if sp.Layout != "table" {
			t.Errorf("%s.Layout = %q, want table", sheetName, sp.Layout)
		}
		if len(sp.Items) != 1 {
			t.Errorf("%s items = %d, want 1", sheetName, len(sp.Items))
			continue
		}
		if !approxEqual(sp.Items[0].ValueNet, 11000.00) {
			t.Errorf("%s ValueNet = %.2f, want 11000.00", sheetName, sp.Items[0].ValueNet)
		}
		if sp.Items[0].Gwarancja != "" {
			t.Errorf("%s Gwarancja = %q, want empty (formula zero should be ignored)", sheetName, sp.Items[0].Gwarancja)
		}
	}

	// Sheet 4: Dane is a dropdown lookup sheet -> 0 items
	if dane, exists := byName["Dane"]; exists && len(dane.Items) != 0 {
		t.Errorf("Dane sheet should have 0 items, got %d", len(dane.Items))
	}
}

func TestParseExcelWorkbook_KalkulatorVariants(t *testing.T) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	_ = f.SetSheetName(f.GetSheetName(0), "Kalkulator")

	// Multi-row Kalkulator header matching real workbook
	_ = f.SetCellValue("Kalkulator", "A2", "LP.")
	_ = f.SetCellValue("Kalkulator", "B2", "Rodzaj(lista)")
	_ = f.SetCellValue("Kalkulator", "C2", "Nazwa Towaru/usługi")
	_ = f.SetCellValue("Kalkulator", "D2", "Stan")
	_ = f.SetCellValue("Kalkulator", "E2", "Gwarancja")
	_ = f.SetCellValue("Kalkulator", "F2", "Link do oferty")
	_ = f.SetCellValue("Kalkulator", "G2", "Dla Nas")
	_ = f.SetCellValue("Kalkulator", "N2", "Dla Klienta")
	_ = f.SetCellValue("Kalkulator", "W2", "Zarobek")

	_ = f.SetCellValue("Kalkulator", "G3", "Cena Zakupu")
	_ = f.SetCellValue("Kalkulator", "K3", "Cena ustalona")

	row4 := map[string]string{
		"G4": "Podaj netto", "H4": "Podaj brutto", "I4": "Netto", "J4": "Brutto",
		"K4": "Netto", "L4": "Brutto", "M4": "Marża", "N4": "Ilość",
		"O4": "Rabat", "P4": "Cena jdn. Netto", "Q4": "Cena jdn. Brutto",
		"R4": "Wartość netto", "S4": "Wartość Brutto", "U4": "Netto", "V4": "Brutto",
		"W4": "Marża",
	}
	for cell, val := range row4 {
		_ = f.SetCellValue("Kalkulator", cell, val)
	}

	pctStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 10}) // 0.00%

	// Row 5: Gross purchase input (1230.00 gross -> 1000.00 net), 15% markup, qty 2, metadata in B/D/E/F
	_ = f.SetCellValue("Kalkulator", "A5", "1.")
	_ = f.SetCellValue("Kalkulator", "B5", "Dysk SSD")
	_ = f.SetCellValue("Kalkulator", "C5", "Samsung 990 Pro 2TB")
	_ = f.SetCellValue("Kalkulator", "D5", "Nowy")
	_ = f.SetCellValue("Kalkulator", "E5", "60 mies.")
	_ = f.SetCellValue("Kalkulator", "F5", "https://example.com/ssd")
	_ = f.SetCellValue("Kalkulator", "H5", "1 230,00 zł")
	_ = f.SetCellValue("Kalkulator", "M5", 0.15)
	_ = f.SetCellStyle("Kalkulator", "M5", "M5", pctStyle)
	_ = f.SetCellValue("Kalkulator", "N5", 2)

	// Row 6: Fixed client price (K6=500) + manual purchase price (U6=400) -> net 400, markup 25%
	_ = f.SetCellValue("Kalkulator", "A6", "2.")
	_ = f.SetCellValue("Kalkulator", "C6", "Usługa montażu")
	_ = f.SetCellValue("Kalkulator", "K6", 500)
	_ = f.SetCellValue("Kalkulator", "N6", 1)
	_ = f.SetCellValue("Kalkulator", "U6", 400)

	// Row 7: Name without price -> skipped with reason
	_ = f.SetCellValue("Kalkulator", "A7", "3.")
	_ = f.SetCellValue("Kalkulator", "C7", "Pozycja bez ceny")
	_ = f.SetCellValue("Kalkulator", "N7", 1)

	// Row 8: Empty template row -> silently ignored
	_ = f.SetCellValue("Kalkulator", "A8", "4.")
	_ = f.SetCellValue("Kalkulator", "I8", 0)
	_ = f.SetCellValue("Kalkulator", "N8", 1)

	// Row 10: Footer section -> stops scanning
	_ = f.SetCellValue("Kalkulator", "A10", "Linki do ofert")
	_ = f.SetCellValue("Kalkulator", "C11", "Nie powinno być wczytane")
	_ = f.SetCellValue("Kalkulator", "G11", 999)

	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("WriteToBuffer: %v", err)
	}

	preview, err := ParseWorkbookForLocale(buf.Bytes(), "test.xlsx", 23.0, nil)
	if err != nil {
		t.Fatalf("ParseWorkbook: %v", err)
	}

	if len(preview.Sheets) != 1 {
		t.Fatalf("expected 1 sheet, got %d", len(preview.Sheets))
	}
	sp := preview.Sheets[0]
	if len(sp.Items) != 2 {
		t.Fatalf("expected 2 items, got %d: %+v", len(sp.Items), sp.Items)
	}

	// Check item 1
	it1 := sp.Items[0]
	if !approxEqual(it1.ValueNet, 1000.00) || !approxEqual(it1.Markup, 15.00) || it1.Quantity != 2 {
		t.Errorf("item 1 mismatch: %+v", it1)
	}
	if it1.Gwarancja != "60 mies." {
		t.Errorf("item 1 Gwarancja = %q, want '60 mies.'", it1.Gwarancja)
	}
	if !strings.Contains(it1.Comments, "Rodzaj: Dysk SSD") || !strings.Contains(it1.Comments, "Stan: Nowy") {
		t.Errorf("item 1 Comments = %q, missing metadata", it1.Comments)
	}
	if strings.Contains(it1.Comments, "https://example.com/ssd") {
		t.Errorf("item 1 Comments should not duplicate normalized link: %q", it1.Comments)
	}
	if it1.Link != "https://example.com/ssd" {
		t.Errorf("item 1 Link = %q, want https://example.com/ssd", it1.Link)
	}

	// Check item 2 (fixed price + manual buy price -> 400 net, 25% markup)
	it2 := sp.Items[1]
	if !approxEqual(it2.ValueNet, 400.00) || !approxEqual(it2.Markup, 25.00) {
		t.Errorf("item 2 mismatch: %+v", it2)
	}

	// Check skipped row (row 7 only, not empty row 8 and not footer row 11)
	if len(sp.Skipped) != 1 || sp.Skipped[0].RowNumber != 7 {
		t.Errorf("expected 1 skipped row (#7), got %+v", sp.Skipped)
	}
}

func TestGenerateExcelTemplate_RoundTrip(t *testing.T) {
	data, err := GenerateTemplateForLocale(nil)
	if err != nil {
		t.Fatalf("GenerateTemplate: %v", err)
	}

	preview, err := ParseWorkbookForLocale(data, "szablon-oferty.xlsx", 23.0, nil)
	if err != nil {
		t.Fatalf("ParseWorkbook on generated template failed: %v", err)
	}
	if len(preview.Sheets) != 1 || preview.Sheets[0].ItemCount != 1 {
		t.Fatalf("expected 1 sheet with 1 example item, got %+v", preview.Sheets)
	}
	it := preview.Sheets[0].Items[0]
	if !approxEqual(it.ValueNet, 12500.00) || !approxEqual(it.Markup, 10.00) || it.Quantity != 1 {
		t.Errorf("unexpected template item: %+v", it)
	}
	if it.Description == "" || it.Link != "https://www.x-kom.pl/" {
		t.Errorf("expected template Description and Link, got %+v", it)
	}
}

func TestParseExcelWorkbook_RejectsInvalidFiles(t *testing.T) {
	// Legacy .xls OLE2 header
	ole2 := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	if _, err := ParseWorkbookForLocale(ole2, "old.xls", 23.0, nil); err == nil || !strings.Contains(err.Error(), ".xls") {
		t.Errorf("expected .xls error, got %v", err)
	}

	// Plain text file
	if _, err := ParseWorkbookForLocale([]byte("not an excel file"), "fake.xlsx", 23.0, nil); err == nil {
		t.Errorf("expected error for non-ZIP file")
	}
}

func TestGenerateExcelTemplateForLocale_EnglishRoundTrip(t *testing.T) {
	enLoc := i18n.Default().Localizer("en", nil)
	data, err := GenerateTemplateForLocale(enLoc)
	if err != nil {
		t.Fatalf("GenerateTemplateForLocale(en): %v", err)
	}

	preview, err := ParseWorkbookForLocale(data, "quote-template.xlsx", 23.0, enLoc)
	if err != nil {
		t.Fatalf("ParseWorkbookForLocale(en) failed: %v", err)
	}
	if len(preview.Sheets) != 1 || preview.Sheets[0].Name != "Quote" || preview.Sheets[0].ItemCount != 1 {
		t.Fatalf("unexpected English template preview: %+v", preview.Sheets)
	}
	it := preview.Sheets[0].Items[0]
	if it.Name != "Sample 2U Server" || !approxEqual(it.ValueNet, 12500.00) || it.Gwarancja != "36 months" {
		t.Errorf("unexpected English template item: %+v", it)
	}
	if it.Description == "" || it.Link != "https://example.com/" {
		t.Errorf("unexpected English template description/link: %+v", it)
	}

	// Verify localized skipped reasons and that "Ethernet" does not falsely match "net".
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "Product Name")
	_ = f.SetCellValue(sheet, "B1", "Ethernet port")
	_ = f.SetCellValue(sheet, "C1", "Unit net price")
	_ = f.SetCellValue(sheet, "D1", "Category")
	_ = f.SetCellValue(sheet, "A2", "Switch")
	_ = f.SetCellValue(sheet, "B2", "10G")
	_ = f.SetCellValue(sheet, "C2", 500)
	_ = f.SetCellValue(sheet, "D2", "Networking")
	_ = f.SetCellValue(sheet, "A3", "NoPriceItem")
	_ = f.SetCellValue(sheet, "C3", 0)
	_ = f.SetCellValue(sheet, "A4", "Subtotal")
	_ = f.SetCellValue(sheet, "C4", 500)

	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("WriteToBuffer: %v", err)
	}
	p2, err := ParseWorkbookForLocale(buf.Bytes(), "en-items.xlsx", 23.0, enLoc)
	if err != nil {
		t.Fatalf("ParseWorkbookForLocale(en-items): %v", err)
	}
	sp := p2.Sheets[0]
	if sp.ItemCount != 1 || !approxEqual(sp.Items[0].ValueNet, 500) {
		t.Fatalf("expected 1 item with net 500, got %+v", sp.Items)
	}
	if !strings.Contains(sp.Items[0].Comments, "Category: Networking") {
		t.Errorf("expected English comment prefix, got %q", sp.Items[0].Comments)
	}
	if len(sp.Skipped) != 1 || sp.Skipped[0].Reason != "missing positive price" {
		t.Errorf("expected English skipped reason, got %+v", sp.Skipped)
	}
}

func TestParseExcelWorkbook_TableDescriptionAndLink_AndOpisOnlyFallback(t *testing.T) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	// Sheet 1: Name + Description + Link + non-URL fallback
	_ = f.SetSheetName(f.GetSheetName(0), "Tabela")
	_ = f.SetCellValue("Tabela", "A1", "Nazwa")
	_ = f.SetCellValue("Tabela", "B1", "Opis")
	_ = f.SetCellValue("Tabela", "C1", "Cena netto")
	_ = f.SetCellValue("Tabela", "D1", "Link")
	_ = f.SetCellValue("Tabela", "A2", "Serwer Dell")
	_ = f.SetCellValue("Tabela", "B2", "CPU Xeon\n64 GB RAM")
	_ = f.SetCellValue("Tabela", "C2", 9000)
	_ = f.SetCellValue("Tabela", "D2", "www.x-kom.pl/p/123")
	_ = f.SetCellValue("Tabela", "A3", "Switch")
	_ = f.SetCellValue("Tabela", "B3", "48 portów PoE+")
	_ = f.SetCellValue("Tabela", "C3", 1200)
	_ = f.SetCellValue("Tabela", "D3", "cennik PDF od dystrybutora")

	// Sheet 2: Backward compatibility when only "Opis" column exists (acts as Name)
	_, _ = f.NewSheet("TylkoOpis")
	_ = f.SetCellValue("TylkoOpis", "A1", "Opis")
	_ = f.SetCellValue("TylkoOpis", "B1", "Cena netto")
	_ = f.SetCellValue("TylkoOpis", "A2", "Usługa wdrożenia")
	_ = f.SetCellValue("TylkoOpis", "B2", 2500)

	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("WriteToBuffer: %v", err)
	}
	preview, err := ParseWorkbookForLocale(buf.Bytes(), "tabela.xlsx", 23.0, nil)
	if err != nil {
		t.Fatalf("ParseWorkbookForLocale: %v", err)
	}
	byName := make(map[string]SheetImportPreview)
	for _, s := range preview.Sheets {
		byName[s.Name] = s
	}

	tab := byName["Tabela"]
	if len(tab.Items) != 2 {
		t.Fatalf("expected 2 items in Tabela, got %+v", tab.Items)
	}
	if tab.Items[0].Name != "Serwer Dell" || tab.Items[0].Description != "CPU Xeon\n64 GB RAM" || tab.Items[0].Link != "https://www.x-kom.pl/p/123" || tab.Items[0].Comments != "" {
		t.Errorf("unexpected row 1: %+v", tab.Items[0])
	}
	if tab.Items[1].Link != "" || !strings.Contains(tab.Items[1].Comments, "cennik PDF od dystrybutora") {
		t.Errorf("expected non-URL link text kept in Comments, got %+v", tab.Items[1])
	}

	only := byName["TylkoOpis"]
	if len(only.Items) != 1 || only.Items[0].Name != "Usługa wdrożenia" || only.Items[0].Description != "" {
		t.Errorf("expected Opis-only sheet to promote Opis to Name, got %+v", only.Items)
	}
}
