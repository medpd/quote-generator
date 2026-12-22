package main

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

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

	preview, err := parseExcelWorkbook(buf.Bytes(), "przykladowa-oferta.xlsx", 23.0)
	if err != nil {
		t.Fatalf("parseExcelWorkbook failed: %v", err)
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

	preview, err := parseExcelWorkbook(buf.Bytes(), "test.xlsx", 23.0)
	if err != nil {
		t.Fatalf("parseExcelWorkbook: %v", err)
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
	if !strings.Contains(it1.Comments, "Rodzaj: Dysk SSD") || !strings.Contains(it1.Comments, "Stan: Nowy") || !strings.Contains(it1.Comments, "https://example.com/ssd") {
		t.Errorf("item 1 Comments = %q, missing metadata", it1.Comments)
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
	data, err := generateExcelTemplate()
	if err != nil {
		t.Fatalf("generateExcelTemplate: %v", err)
	}

	preview, err := parseExcelWorkbook(data, "szablon-oferty.xlsx", 23.0)
	if err != nil {
		t.Fatalf("parseExcelWorkbook on generated template failed: %v", err)
	}
	if len(preview.Sheets) != 1 || preview.Sheets[0].ItemCount != 1 {
		t.Fatalf("expected 1 sheet with 1 example item, got %+v", preview.Sheets)
	}
	it := preview.Sheets[0].Items[0]
	if !approxEqual(it.ValueNet, 12500.00) || !approxEqual(it.Markup, 10.00) || it.Quantity != 1 {
		t.Errorf("unexpected template item: %+v", it)
	}
}

func TestParseExcelWorkbook_RejectsInvalidFiles(t *testing.T) {
	// Legacy .xls OLE2 header
	ole2 := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	if _, err := parseExcelWorkbook(ole2, "old.xls", 23.0); err == nil || !strings.Contains(err.Error(), ".xls") {
		t.Errorf("expected .xls error, got %v", err)
	}

	// Plain text file
	if _, err := parseExcelWorkbook([]byte("not an excel file"), "fake.xlsx", 23.0); err == nil {
		t.Errorf("expected error for non-ZIP file")
	}
}

func TestImportHandlers_PreviewConfirmAndTemplate(t *testing.T) {
	app, store := newTestServer(t)
	u := seedUser(t, store, "import@test.com", "pass", false)
	handler := app.routes()

	// 1. Download template
	tmplReq := httptest.NewRequest(http.MethodGet, "/import/template.xlsx", nil)
	attachSession(tmplReq, app, u)
	tmplW := httptest.NewRecorder()
	handler.ServeHTTP(tmplW, tmplReq)
	if tmplW.Code != http.StatusOK {
		t.Fatalf("GET /import/template.xlsx status = %d, want 200", tmplW.Code)
	}
	tmplBytes := tmplW.Body.Bytes()

	// 2. Upload template to /import/preview
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "moja-oferta.xlsx")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(tmplBytes)
	_ = mw.Close()

	prevReq := httptest.NewRequest(http.MethodPost, "/import/preview", &body)
	prevReq.Header.Set("Content-Type", mw.FormDataContentType())
	attachSession(prevReq, app, u)
	prevW := httptest.NewRecorder()
	handler.ServeHTTP(prevW, prevReq)
	if prevW.Code != http.StatusOK {
		t.Fatalf("POST /import/preview status = %d, body = %s", prevW.Code, prevW.Body.String())
	}

	var preview WorkbookImportPreview
	if err := json.Unmarshal(prevW.Body.Bytes(), &preview); err != nil {
		t.Fatalf("decode preview JSON: %v", err)
	}
	if len(preview.Sheets) != 1 || len(preview.Sheets[0].Items) != 1 {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	// Seed an existing record to verify append vs replace
	seedRecord(t, store, u.ID, "Existing Item", "50.00", 1, "0.00")

	// 3. Confirm import (append mode)
	confirmBody := `{"filename":"przykladowa-oferta.xlsx","sheet":"Kalkulator","replace_draft":false,"items":[{"name":"Serwer rack 2U","value_net":10000,"quantity":1,"markup":10,"gwarancja":"36 mies.","comments":"Rodzaj: Serwer"}]}`
	confReq := httptest.NewRequest(http.MethodPost, "/import/excel", strings.NewReader(confirmBody))
	confReq.Header.Set("Content-Type", "application/json")
	attachSession(confReq, app, u)
	confW := httptest.NewRecorder()
	handler.ServeHTTP(confW, confReq)
	if confW.Code != http.StatusOK {
		t.Fatalf("POST /import/excel append status = %d, body = %s", confW.Code, confW.Body.String())
	}

	records, err := store.GetAll(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records after append import, got %d", len(records))
	}
	if records[0].Name != "Existing Item" || records[1].Name != "Serwer rack 2U" || records[1].Value != "10000.00" || records[1].Markup != "10.00" {
		t.Errorf("unexpected records after append: %+v", records)
	}

	// 4. Confirm import (replace mode)
	replaceBody := `{"filename":"nowa.xlsx","sheet":"Oferta","replace_draft":true,"items":[{"name":"Switch 24p","value_net":1200.5,"quantity":2,"markup":10,"gwarancja":"24 mies.","comments":""}]}`
	repReq := httptest.NewRequest(http.MethodPost, "/import/excel", strings.NewReader(replaceBody))
	repReq.Header.Set("Content-Type", "application/json")
	attachSession(repReq, app, u)
	repW := httptest.NewRecorder()
	handler.ServeHTTP(repW, repReq)
	if repW.Code != http.StatusOK {
		t.Fatalf("POST /import/excel replace status = %d, body = %s", repW.Code, repW.Body.String())
	}

	recordsAfterReplace, _ := store.GetAll(context.Background(), u.ID)
	if len(recordsAfterReplace) != 1 || recordsAfterReplace[0].Name != "Switch 24p" || recordsAfterReplace[0].Value != "1200.50" {
		t.Errorf("unexpected records after replace: %+v", recordsAfterReplace)
	}

	// 5. Reject invalid import item (negative price)
	badReq := httptest.NewRequest(http.MethodPost, "/import/excel", strings.NewReader(`{"items":[{"name":"Bad","value_net":-10,"quantity":1,"markup":0}]}`))
	badReq.Header.Set("Content-Type", "application/json")
	attachSession(badReq, app, u)
	badW := httptest.NewRecorder()
	handler.ServeHTTP(badW, badReq)
	if badW.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for negative value_net, got %d", badW.Code)
	}

	// 6. Reject .xls extension in preview
	var xlsBody bytes.Buffer
	xlsMW := multipart.NewWriter(&xlsBody)
	xlsPart, _ := xlsMW.CreateFormFile("file", "legacy.xls")
	_, _ = xlsPart.Write([]byte{0xD0, 0xCF, 0x11, 0xE0})
	_ = xlsMW.Close()

	xlsReq := httptest.NewRequest(http.MethodPost, "/import/preview", &xlsBody)
	xlsReq.Header.Set("Content-Type", xlsMW.FormDataContentType())
	attachSession(xlsReq, app, u)
	xlsW := httptest.NewRecorder()
	handler.ServeHTTP(xlsW, xlsReq)
	if xlsW.Code != http.StatusBadRequest || !strings.Contains(xlsW.Body.String(), ".xls") {
		t.Errorf("expected 400 mentioning .xls, got %d: %s", xlsW.Code, xlsW.Body.String())
	}
}
