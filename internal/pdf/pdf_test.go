package pdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/hex"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
)

func sampleQuote(id, version int, vatRate float64) *model.Quote {
	return &model.Quote{
		ID:                id,
		UserID:            1,
		Name:              "Modernizacja serwerowni Łódź",
		ClientCompanyName: "Żółć & Synowie Sp. z o.o.",
		QuoteNumber:       "20261222-1-abcd",
		Status:            model.QuoteStatusActive,
		Version:           version,
		VATRate:           vatRate,
		CreatedAt:         time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC),
	}
}

func sampleSeller() SellerInfo {
	return SellerInfo{
		Name:           "Gęś Tech Solutions S.A.",
		Address:        "ul. Świętokrzyska 15, 00-001 Warszawa",
		Email:          "oferty@gestech.pl",
		Phone:          "+48 22 123 45 67",
		VatID:          "PL5250001234",
		Footer:         "Dziękujemy za zaufanie.\nOferta nie stanowi wiążącej umowy handlowej.",
		PaymentDetails: "Przelew 14 dni\nPL 12 1020 1013 0000 0000 0000 0000",
	}
}

func sampleItems(vatRate float64) ([]model.DisplayRecord, model.Totals) {
	items := []model.DisplayRecord{
		{
			ID:        1,
			Name:      "Serwer rack 2U z obsługą wirtualizacji Łódź",
			Value:     12500.50,
			Quantity:  1,
			Markup:    0,
			VATRate:   vatRate,
			Gwarancja: "36 mies.",
		},
		{
			ID:        2,
			Name:      "Przełącznik zarządzalny 48-portowy PoE+",
			Value:     1500.00,
			Quantity:  2,
			Markup:    0,
			VATRate:   vatRate,
			Gwarancja: "24 mies.",
		},
	}
	var db []model.DBRecord
	for _, it := range items {
		db = append(db, model.DBRecord{
			ID:        it.ID,
			Name:      it.Name,
			Value:     strconv.FormatFloat(it.Value, 'f', 2, 64),
			Quantity:  it.Quantity,
			Markup:    strconv.FormatFloat(it.Markup, 'f', 2, 64),
			Gwarancja: it.Gwarancja,
		})
	}
	return model.DBRecordsToDisplayRecords(context.Background(), nil, db, vatRate)
}

func TestRender_ModernAndClassic_PLAndEN(t *testing.T) {
	warsaw, _ := time.LoadLocation("Europe/Warsaw")
	items, totals := sampleItems(23.0)
	issueDate := time.Date(2026, 12, 22, 0, 0, 0, 0, warsaw)
	validUntil := time.Date(2027, 1, 21, 0, 0, 0, 0, warsaw)

	cases := []struct {
		name      string
		layout    Layout
		lang      string
		wantTexts []string
	}{
		{
			name:   "modern PL",
			layout: LayoutModern,
			lang:   "pl",
			wantTexts: []string{
				"Gęś Tech Solutions S.A.",
				"Żółć & Synowie Sp. z o.o.",
				"Modernizacja serwerowni Łódź",
				"WARTOŚĆ OFERTY BRUTTO",
				"GWARANCJA",
				"ILOŚĆ",
				"12\u00a0500,50\u00a0PLN",
				"1500,00\u00a0PLN",
				"22.12.2026",
				"21.01.2027",
				"Strona 1 z 1",
			},
		},
		{
			name:   "classic PL",
			layout: LayoutClassic,
			lang:   "pl",
			wantTexts: []string{
				"OFERTA",
				"Gęś Tech Solutions S.A.",
				"Żółć & Synowie Sp. z o.o.",
				"12\u00a0500,50\u00a0PLN",
				"1500,00\u00a0PLN",
				"22.12.2026",
				"21.01.2027",
				"Strona 1 z 1",
			},
		},
		{
			name:   "modern EN",
			layout: LayoutModern,
			lang:   "en",
			wantTexts: []string{
				"COMMERCIAL QUOTE",
				"Gęś Tech Solutions S.A.",
				"Żółć & Synowie Sp. z o.o.",
				"PLN\u00a012,500.50",
				"PLN\u00a01,500.00",
				"2026-12-22",
				"2027-01-21",
				"Page 1 of 1",
			},
		},
		{
			name:   "classic EN",
			layout: LayoutClassic,
			lang:   "en",
			wantTexts: []string{
				"QUOTE",
				"PLN\u00a012,500.50",
				"PLN\u00a01,500.00",
				"2026-12-22",
				"2027-01-21",
				"Page 1 of 1",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := Document{
				Layout:     tc.layout,
				Localizer:  i18n.Default().Localizer(tc.lang, warsaw),
				Quote:      sampleQuote(42, 2, 23.0),
				Items:      items,
				Totals:     totals,
				VATRatePct: 23.0,
				Seller:     sampleSeller(),
				IssueDate:  issueDate,
				ValidUntil: validUntil,
			}

			pdfBytes, err := Render(doc)
			if err != nil {
				t.Fatalf("Render failed: %v", err)
			}
			assertValidPDF(t, pdfBytes)

			if pages := countPDFPages(pdfBytes); pages != 1 {
				t.Errorf("page count = %d, want 1", pages)
			}

			text := extractPDFText(t, pdfBytes)
			for _, want := range tc.wantTexts {
				if !strings.Contains(text, want) {
					t.Errorf("extracted PDF text missing %q\n--- text ---\n%s", want, text)
				}
			}
			if strings.Contains(text, "v2") {
				t.Errorf("extracted PDF text should not contain version marker \"v2\"\n--- text ---\n%s", text)
			}
		})
	}
}

func TestRender_MultiPagePaginationAndRepeatedHeaders(t *testing.T) {
	items := make([]model.DisplayRecord, 0, 45)
	for i := 1; i <= 45; i++ {
		items = append(items, model.DisplayRecord{
			ID:        i,
			Name:      "Pozycja testowa nr " + strconv.Itoa(i) + " — szczegółowy opis urządzenia sieciowego z montażem w szafie RACK i konfiguracją VLAN",
			Value:     250.00 + float64(i)*10,
			Quantity:  1 + i%3,
			Markup:    5.0,
			VATRate:   23.0,
			Gwarancja: "24 mies.",
		})
	}
	var db []model.DBRecord
	for _, it := range items {
		db = append(db, model.DBRecord{
			ID:        it.ID,
			Name:      it.Name,
			Value:     strconv.FormatFloat(it.Value, 'f', 2, 64),
			Quantity:  it.Quantity,
			Markup:    strconv.FormatFloat(it.Markup, 'f', 2, 64),
			Gwarancja: it.Gwarancja,
		})
	}
	disp, totals := model.DBRecordsToDisplayRecords(context.Background(), nil, db, 23.0)

	for _, layout := range []Layout{LayoutModern, LayoutClassic} {
		t.Run(string(layout), func(t *testing.T) {
			seller := sampleSeller()
			seller.Footer = strings.Repeat("Dodatkowa uwaga końcowa z polskimi znakami ąćęłńóśźż. ", 8)
			doc := Document{
				Layout:     layout,
				Localizer:  i18n.Default().Localizer("pl", time.UTC),
				Quote:      sampleQuote(100, 1, 23.0),
				Items:      disp,
				Totals:     totals,
				VATRatePct: 23.0,
				Seller:     seller,
				IssueDate:  time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
				ValidUntil: time.Date(2027, 1, 21, 0, 0, 0, 0, time.UTC),
			}

			pdfBytes, err := Render(doc)
			if err != nil {
				t.Fatalf("Render multi-page failed: %v", err)
			}
			assertValidPDF(t, pdfBytes)

			pages := countPDFPages(pdfBytes)
			if pages < 2 {
				t.Fatalf("expected >= 2 pages for 45 wrapped items, got %d", pages)
			}

			text := extractPDFText(t, pdfBytes)
			// Table header repeats on every page with table rows (totals-only trailing page won't have a header).
			if occ := strings.Count(text, "GWARANCJA"); occ < pages-1 {
				t.Errorf("expected table header GWARANCJA to repeat at least %d times across %d pages, got %d", pages-1, pages, occ)
			}
			for p := 1; p <= pages; p++ {
				marker := "Strona " + strconv.Itoa(p) + " z " + strconv.Itoa(pages)
				if !strings.Contains(text, marker) {
					t.Errorf("missing running page counter %q", marker)
				}
			}
		})
	}
}

func TestRender_ColumnHiding(t *testing.T) {
	items, totals := sampleItems(23.0)
	cols, err := ParseHiddenColumns("unit_net,unit_gross,line_net,warranty")
	if err != nil {
		t.Fatalf("ParseHiddenColumns: %v", err)
	}
	doc := Document{
		Layout:     LayoutModern,
		Localizer:  i18n.Default().Localizer("pl", time.UTC),
		Quote:      sampleQuote(7, 1, 23.0),
		Items:      items,
		Totals:     totals,
		VATRatePct: 23.0,
		Seller:     sampleSeller(),
		Columns:    cols,
	}

	pdfBytes, err := Render(doc)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	assertValidPDF(t, pdfBytes)
	text := extractPDFText(t, pdfBytes)
	flat := strings.ReplaceAll(text, "\n", " ")
	for _, hidden := range []string{"GWARANCJA", "CENA JDN. NETTO", "CENA JDN. BRUTTO", "WARTOŚĆ NETTO"} {
		if strings.Contains(flat, hidden) {
			t.Errorf("hidden column header %q should not appear in PDF", hidden)
		}
	}
	if !strings.Contains(flat, "WARTOŚĆ BRUTTO") {
		t.Errorf("visible column header WARTOŚĆ BRUTTO missing")
	}
}

func TestRender_EdgeCases(t *testing.T) {
	t.Run("empty items", func(t *testing.T) {
		doc := Document{
			Layout:     LayoutModern,
			Localizer:  i18n.Default().Localizer("pl", time.UTC),
			Quote:      sampleQuote(1, 1, 23.0),
			Items:      nil,
			Totals:     model.Totals{},
			VATRatePct: 23.0,
			Seller:     sampleSeller(),
		}
		pdfBytes, err := Render(doc)
		if err != nil {
			t.Fatalf("Render empty items: %v", err)
		}
		assertValidPDF(t, pdfBytes)
		if !strings.Contains(extractPDFText(t, pdfBytes), "Brak pozycji w tej ofercie.") {
			t.Errorf("missing empty items notice")
		}
	})

	t.Run("long unbroken SKU and huge 9-digit total", func(t *testing.T) {
		sku := strings.Repeat("SKU-ABCDEFGH-0123456789-", 6)
		items := []model.DisplayRecord{
			{ID: 1, Name: sku, Value: 123456789.99, Quantity: 1, VATRate: 23.0, Gwarancja: "60 mies."},
		}
		totals := model.Totals{
			SumTotalValue:           123456789.99,
			SumTotalValueWithMarkup: 123456789.99,
			SumVAT:                  28395061.70,
			SumTotalValueWithVAT:    151851851.69,
		}
		doc := Document{
			Layout:     LayoutModern,
			Localizer:  i18n.Default().Localizer("pl", time.UTC),
			Quote:      sampleQuote(2, 1, 23.0),
			Items:      items,
			Totals:     totals,
			VATRatePct: 23.0,
			Seller:     sampleSeller(),
		}
		pdfBytes, err := Render(doc)
		if err != nil {
			t.Fatalf("Render huge values: %v", err)
		}
		assertValidPDF(t, pdfBytes)
		if !strings.Contains(extractPDFText(t, pdfBytes), "151\u00a0851\u00a0851,69\u00a0PLN") {
			t.Errorf("missing 9-digit grand total in PDF")
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		if _, err := Render(Document{}); err == nil {
			t.Error("expected error for nil Quote")
		}
		if _, err := Render(Document{Quote: sampleQuote(1, 1, 23), Layout: "bogus"}); err == nil {
			t.Error("expected error for unsupported layout")
		}
		if _, err := ParseHiddenColumns("unit_net,unknown_col"); err == nil {
			t.Error("expected error for unknown column key")
		}
	})

	t.Run("NBSP-safe wrapping", func(t *testing.T) {
		c, err := newCanvas(20)
		if err != nil {
			t.Fatalf("newCanvas: %v", err)
		}
		if err := c.setFont(false, 9); err != nil {
			t.Fatalf("setFont: %v", err)
		}
		text := "Cena wynosi 12\u00a0500,50\u00a0PLN netto"
		lines := c.wrapLines(text, 28.0)
		for _, line := range lines {
			if strings.Contains(line, "12") && !strings.Contains(line, "12\u00a0500,50\u00a0PLN") {
				t.Errorf("wrapLines broke NBSP-joined token across lines: %q", lines)
			}
		}
	})
}

func TestFilenameAndContentDisposition(t *testing.T) {
	doc := Document{
		Localizer: i18n.Default().Localizer("pl", time.UTC),
		Quote: &model.Quote{
			ID:          5,
			QuoteNumber: "20261222/1\r\n\"evil\"",
			Version:     3,
		},
	}
	name := BuildFilename(doc)
	if strings.ContainsAny(name, "\r\n\"/\\") {
		t.Fatalf("unsafe filename: %q", name)
	}
	if !strings.HasPrefix(name, "Oferta_") || !strings.HasSuffix(name, ".pdf") || strings.Contains(name, "_v3") {
		t.Errorf("unexpected filename: %q", name)
	}

	cd := ContentDisposition("attachment", "Oferta_Łódź\r\n;\"x\".pdf")
	if strings.ContainsAny(cd, "\r\n") {
		t.Fatalf("CRLF leaked into Content-Disposition: %q", cd)
	}
	if !strings.HasPrefix(cd, `attachment; filename="Oferta_Lodz_x.pdf"; filename*=UTF-8''`) {
		t.Errorf("unexpected Content-Disposition: %q", cd)
	}
	if !strings.Contains(cd, "%C5%81%C3%B3d%C5%BA") {
		t.Errorf("expected UTF-8 percent-encoded Polish chars in filename*, got %q", cd)
	}

	cdInline := ContentDisposition("inline", "Quote_1.pdf")
	if !strings.HasPrefix(cdInline, "inline; ") {
		t.Errorf("expected inline disposition, got %q", cdInline)
	}
}

func TestRender_ConcurrentSafety(t *testing.T) {
	items, totals := sampleItems(23.0)
	var wg sync.WaitGroup
	errs := make(chan error, 16)

	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			layout := LayoutModern
			if idx%2 == 1 {
				layout = LayoutClassic
			}
			lang := "pl"
			if idx%4 >= 2 {
				lang = "en"
			}
			data, err := Render(Document{
				Layout:     layout,
				Localizer:  i18n.Default().Localizer(lang, time.UTC),
				Quote:      sampleQuote(idx+1, 1, 23.0),
				Items:      items,
				Totals:     totals,
				VATRatePct: 23.0,
				Seller:     sampleSeller(),
				IssueDate:  time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
				ValidUntil: time.Date(2027, 1, 21, 0, 0, 0, 0, time.UTC),
			})
			if err != nil {
				errs <- err
				return
			}
			if !bytes.HasPrefix(data, []byte("%PDF-1.")) {
				errs <- io.ErrUnexpectedEOF
			}
		}(i)
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent render error: %v", err)
	}
}

func assertValidPDF(t *testing.T, data []byte) {
	t.Helper()
	if !bytes.HasPrefix(data, []byte("%PDF-1.")) {
		t.Fatalf("PDF missing %%PDF-1.x header (got %q)", string(data[:min(len(data), 16)]))
	}
	if !bytes.Contains(data[max(len(data)-64, 0):], []byte("%%EOF")) {
		t.Fatalf("PDF missing %%%%EOF trailer")
	}
}

var (
	pdfPageObjRe  = regexp.MustCompile(`/Type\s*/Page\b`)
	pdfObjHdrRe   = regexp.MustCompile(`(\d+)\s+0\s+obj\b`)
	pdfLengthRe   = regexp.MustCompile(`/Length\s+(\d+)`)
	pdfToUniRefRe = regexp.MustCompile(`/ToUnicode\s+(\d+)\s+0\s+R`)
	pdfFontRefRe  = regexp.MustCompile(`/F(\d+)\s+(\d+)\s+0\s+R`)
	bfCharRe      = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	bfRangeRe     = regexp.MustCompile(`<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>`)
	fontSelectRe  = regexp.MustCompile(`/F(\d+)\s+[\d.]+\s+Tf`)
	hexTextOpRe   = regexp.MustCompile(`<(?:[0-9A-Fa-f]+)>\s*Tj|\[[^\]]*\]\s*TJ`)
	hexStrRe      = regexp.MustCompile(`<([0-9A-Fa-f]+)>`)
)

func countPDFPages(data []byte) int {
	return len(pdfPageObjRe.FindAllIndex(data, -1))
}

func decompressPDFStream(raw []byte) []byte {
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return raw
	}
	defer func() { _ = r.Close() }()
	out, err := io.ReadAll(r)
	if err != nil {
		return raw
	}
	return out
}

func decodeUTF16BEHex(h string) string {
	b, err := hex.DecodeString(h)
	if err != nil || len(b)%2 != 0 {
		return ""
	}
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	return string(utf16.Decode(units))
}

func parseToUnicodeCMap(data []byte) map[uint16]string {
	m := make(map[uint16]string)
	s := string(data)
	for {
		start := strings.Index(s, "beginbfchar")
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], "endbfchar")
		if end < 0 {
			break
		}
		block := s[start : start+end]
		for _, match := range bfCharRe.FindAllStringSubmatch(block, -1) {
			cid, err := strconv.ParseUint(match[1], 16, 16)
			if err != nil {
				continue
			}
			m[uint16(cid)] = decodeUTF16BEHex(match[2])
		}
		s = s[start+end+len("endbfchar"):]
	}
	s = string(data)
	for {
		start := strings.Index(s, "beginbfrange")
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], "endbfrange")
		if end < 0 {
			break
		}
		block := s[start : start+end]
		for _, match := range bfRangeRe.FindAllStringSubmatch(block, -1) {
			lo, err1 := strconv.ParseUint(match[1], 16, 16)
			hi, err2 := strconv.ParseUint(match[2], 16, 16)
			base, err3 := strconv.ParseUint(match[3], 16, 16)
			if err1 != nil || err2 != nil || err3 != nil {
				continue
			}
			for cid := lo; cid <= hi; cid++ {
				m[uint16(cid)] = string(rune(base + (cid - lo)))
			}
		}
		s = s[start+end+len("endbfrange"):]
	}
	return m
}

type parsedPDFObj struct {
	dict   string
	stream []byte
}

func parsePDFObjects(data []byte) map[string]parsedPDFObj {
	objs := make(map[string]parsedPDFObj)
	indices := pdfObjHdrRe.FindAllSubmatchIndex(data, -1)
	for _, idx := range indices {
		id := string(data[idx[2]:idx[3]])
		rest := data[idx[1]:]
		endIdx := bytes.Index(rest, []byte("endobj"))
		if endIdx < 0 {
			continue
		}
		// If the object has a stream with /Length N, slice exact bytes so binary content
		// containing "endobj" or "endstream" never confuses parsing.
		streamMarker := bytes.Index(rest, []byte("stream"))
		if streamMarker >= 0 && streamMarker < endIdx {
			dict := string(rest[:streamMarker])
			afterStream := rest[streamMarker+len("stream"):]
			if len(afterStream) >= 2 && afterStream[0] == '\r' && afterStream[1] == '\n' {
				afterStream = afterStream[2:]
			} else if len(afterStream) >= 1 && (afterStream[0] == '\n' || afterStream[0] == '\r') {
				afterStream = afterStream[1:]
			}
			if lm := pdfLengthRe.FindStringSubmatch(dict); lm != nil {
				if n, err := strconv.Atoi(lm[1]); err == nil && n >= 0 && n <= len(afterStream) {
					objs[id] = parsedPDFObj{dict: dict, stream: afterStream[:n]}
					continue
				}
			}
			if es := bytes.Index(afterStream, []byte("endstream")); es >= 0 {
				objs[id] = parsedPDFObj{dict: dict, stream: bytes.TrimRight(afterStream[:es], "\r\n")}
				continue
			}
		}
		objs[id] = parsedPDFObj{dict: string(rest[:endIdx])}
	}
	return objs
}

// extractPDFText decompresses Flate content streams and maps glyph IDs through each
// font's /ToUnicode CMap to recover the exact UTF-8 text contained in a PDF.
func extractPDFText(t *testing.T, data []byte) string {
	t.Helper()

	objs := parsePDFObjects(data)
	fontToUni := make(map[string]string)
	fNameToFontObj := make(map[string]string)
	for id, obj := range objs {
		if um := pdfToUniRefRe.FindStringSubmatch(obj.dict); um != nil {
			fontToUni[id] = um[1]
		}
		for _, fm := range pdfFontRefRe.FindAllStringSubmatch(obj.dict, -1) {
			fNameToFontObj["F"+fm[1]] = fm[2]
		}
	}

	cmaps := make(map[string]map[uint16]string)
	for fName, fontObjID := range fNameToFontObj {
		uniID, ok := fontToUni[fontObjID]
		if !ok {
			continue
		}
		if len(objs[uniID].stream) == 0 {
			continue
		}
		cmaps[fName] = parseToUnicodeCMap(decompressPDFStream(objs[uniID].stream))
	}

	merged := make(map[uint16]string)
	for _, cm := range cmaps {
		for k, v := range cm {
			if _, exists := merged[k]; !exists {
				merged[k] = v
			}
		}
	}

	var out strings.Builder
	for _, obj := range objs {
		if len(obj.stream) == 0 {
			continue
		}
		stream := decompressPDFStream(obj.stream)
		if !bytes.Contains(stream, []byte("BT")) || !bytes.Contains(stream, []byte("ET")) {
			continue
		}
		if bytes.Contains(stream, []byte("begincmap")) {
			continue
		}

		text := string(stream)
		activeFont := ""
		type tok struct {
			pos  int
			kind string
			val  string
		}
		var tokens []tok
		for _, fm := range fontSelectRe.FindAllStringSubmatchIndex(text, -1) {
			tokens = append(tokens, tok{pos: fm[0], kind: "font", val: "F" + text[fm[2]:fm[3]]})
		}
		for _, tm := range hexTextOpRe.FindAllStringIndex(text, -1) {
			tokens = append(tokens, tok{pos: tm[0], kind: "text", val: text[tm[0]:tm[1]]})
		}
		for i := 1; i < len(tokens); i++ {
			for j := i; j > 0 && tokens[j].pos < tokens[j-1].pos; j-- {
				tokens[j], tokens[j-1] = tokens[j-1], tokens[j]
			}
		}

		for _, tk := range tokens {
			if tk.kind == "font" {
				activeFont = tk.val
				continue
			}
			cmap := cmaps[activeFont]
			if len(cmap) == 0 {
				cmap = merged
			}
			for _, hs := range hexStrRe.FindAllStringSubmatch(tk.val, -1) {
				raw, err := hex.DecodeString(hs[1])
				if err != nil {
					continue
				}
				for i := 0; i+1 < len(raw); i += 2 {
					cid := uint16(raw[i])<<8 | uint16(raw[i+1])
					if ch, ok := cmap[cid]; ok {
						out.WriteString(ch)
					}
				}
			}
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func TestRender_ClientSnapshotDetails_AndLegacyNameOnly(t *testing.T) {
	items, totals := sampleItems(23.0)
	warsaw, _ := time.LoadLocation("Europe/Warsaw")
	issueDate := time.Date(2026, 12, 23, 0, 0, 0, 0, warsaw)
	validUntil := time.Date(2027, 1, 22, 0, 0, 0, 0, warsaw)

	richQuote := sampleQuote(42, 1, 23.0)
	richQuote.ClientAddress = "ul. Przykładowa 7\n00-950 Warszawa"
	richQuote.ClientVatID = "PL5259998877"
	richQuote.ClientContactName = "Katarzyna Zielińska"
	richQuote.ClientEmail = "katarzyna@klient.pl"
	richQuote.ClientPhone = "+48 600 700 800"

	for _, layout := range []Layout{LayoutModern, LayoutClassic} {
		for _, lang := range []string{"pl", "en"} {
			loc := i18n.Default().Localizer(lang, warsaw)
			pdfBytes, err := Render(Document{
				Layout:     layout,
				Localizer:  loc,
				Quote:      richQuote,
				Items:      items,
				Totals:     totals,
				VATRatePct: 23.0,
				Seller:     sampleSeller(),
				IssueDate:  issueDate,
				ValidUntil: validUntil,
			})
			if err != nil {
				t.Fatalf("Render(%s, %s) rich client: %v", layout, lang, err)
			}
			extracted := extractPDFText(t, pdfBytes)
			for _, want := range []string{"ul. Przykładowa 7", "00-950 Warszawa", "PL5259998877", "Katarzyna Zielińska", "katarzyna@klient.pl", "+48 600 700 800"} {
				if !strings.Contains(extracted, want) {
					t.Errorf("PDF(%s, %s) missing client field %q", layout, lang, want)
				}
			}
		}
	}

	// Legacy name-only quote must continue rendering cleanly.
	legacyQuote := sampleQuote(7, 1, 23.0)
	pdfBytes, err := Render(Document{
		Layout:     LayoutModern,
		Localizer:  i18n.Default().Localizer("pl", warsaw),
		Quote:      legacyQuote,
		Items:      items,
		Totals:     totals,
		VATRatePct: 23.0,
		Seller:     sampleSeller(),
		IssueDate:  issueDate,
		ValidUntil: validUntil,
	})
	if err != nil {
		t.Fatalf("Render legacy quote: %v", err)
	}
	if !strings.Contains(extractPDFText(t, pdfBytes), legacyQuote.ClientCompanyName) {
		t.Errorf("legacy quote PDF missing client company name")
	}
}

func TestColumnVisibility_HiddenKeysRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		vis  ColumnVisibility
		want string
	}{
		{"none hidden", ColumnVisibility{}, ""},
		{"subset hidden", ColumnVisibility{HideUnitGross: true, HideWarranty: true}, "unit_gross,warranty"},
		{"all hidden", ColumnVisibility{
			HideUnitNet:   true,
			HideUnitGross: true,
			HideLineNet:   true,
			HideLineGross: true,
			HideWarranty:  true,
			HideSubject:   true,
		}, "unit_net,unit_gross,line_net,line_gross,warranty,subject"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.vis.HiddenKeys()
			if got != tc.want {
				t.Fatalf("HiddenKeys() = %q, want %q", got, tc.want)
			}
			parsed, err := ParseHiddenColumns(got)
			if err != nil {
				t.Fatalf("ParseHiddenColumns(%q) failed: %v", got, err)
			}
			if parsed != tc.vis {
				t.Fatalf("round-trip got %+v, want %+v", parsed, tc.vis)
			}
		})
	}
}

func TestRender_HideSubject(t *testing.T) {
	items, totals := sampleItems(23.0)
	base := Document{
		Layout:     LayoutModern,
		Localizer:  i18n.Default().Localizer("pl", time.UTC),
		Quote:      sampleQuote(7, 1, 23.0),
		Items:      items,
		Totals:     totals,
		VATRatePct: 23.0,
		Seller:     sampleSeller(),
	}

	shownBytes, err := Render(base)
	if err != nil {
		t.Fatalf("Render shown subject: %v", err)
	}
	shownText := extractPDFText(t, shownBytes)
	if !strings.Contains(shownText, "Dotyczy:") || !strings.Contains(shownText, "Modernizacja serwerowni Łódź") {
		t.Errorf("expected Dotyczy line and quote name when HideSubject=false:\n%s", shownText)
	}

	hidden := base
	hidden.Columns = ColumnVisibility{HideSubject: true}
	hiddenBytes, err := Render(hidden)
	if err != nil {
		t.Fatalf("Render hidden subject: %v", err)
	}
	assertValidPDF(t, hiddenBytes)
	hiddenText := extractPDFText(t, hiddenBytes)
	if strings.Contains(hiddenText, "Dotyczy:") || strings.Contains(hiddenText, "Modernizacja serwerowni Łódź") {
		t.Errorf("expected Dotyczy line and quote name omitted when HideSubject=true:\n%s", hiddenText)
	}
}

func TestRender_DescriptionShownAndInternalLinkCommentsHidden(t *testing.T) {
	items := []model.DisplayRecord{
		{
			ID:          1,
			Name:        "Serwer Dell PowerEdge R750",
			Value:       14500.00,
			Quantity:    1,
			Markup:      10.0,
			VATRate:     23.0,
			Gwarancja:   "36 mies.",
			Description: "2x Xeon Silver 4314, 64 GB DDR4 ECC\n2x 960 GB SSD NVMe w konfiguracji RAID 1",
			Link:        "https://secret-supplier.example/internal-sku-9999",
			Comments:    "TAJNA MARZA DOSTAWCY ABC",
		},
		{
			ID:       2,
			Name:     "Szafa rack 19 cali 24U",
			Value:    2100.00,
			Quantity: 1,
			VATRate:  23.0,
			Link:     "https://allegro.pl/oferta/tajny-link-123456",
		},
	}
	totals := model.Totals{
		SumTotalValue:           16600.00,
		SumTotalMarkup:          1450.00,
		SumTotalValueWithMarkup: 18050.00,
		SumVAT:                  4151.50,
		SumTotalValueWithVAT:    22201.50,
	}

	for _, layout := range []Layout{LayoutModern, LayoutClassic} {
		for _, lang := range []string{"pl", "en"} {
			t.Run(string(layout)+"_"+lang, func(t *testing.T) {
				pdfBytes, err := Render(Document{
					Layout:     layout,
					Localizer:  i18n.Default().Localizer(lang, time.UTC),
					Quote:      sampleQuote(55, 1, 23.0),
					Items:      items,
					Totals:     totals,
					VATRatePct: 23.0,
					Seller:     sampleSeller(),
				})
				if err != nil {
					t.Fatalf("Render failed: %v", err)
				}
				assertValidPDF(t, pdfBytes)
				text := extractPDFText(t, pdfBytes)
				for _, want := range []string{"Serwer Dell PowerEdge R750", "2x Xeon Silver 4314", "RAID 1"} {
					if !strings.Contains(text, want) {
						t.Errorf("PDF missing expected description text %q\n--- text ---\n%s", want, text)
					}
				}
				for _, secret := range []string{"secret-supplier.example", "internal-sku-9999", "allegro.pl", "tajny-link-123456", "TAJNA MARZA"} {
					if strings.Contains(text, secret) {
						t.Errorf("PDF leaked internal field %q in extracted text", secret)
					}
					if bytes.Contains(pdfBytes, []byte(secret)) {
						t.Errorf("PDF leaked internal field %q in raw PDF bytes", secret)
					}
				}
			})
		}
	}

	// Verify multi-page pagination when descriptions are long.
	many := make([]model.DisplayRecord, 0, 20)
	for i := 1; i <= 20; i++ {
		many = append(many, model.DisplayRecord{
			ID:          i,
			Name:        "Pozycja rozbudowana #" + strconv.Itoa(i),
			Value:       1000.00,
			Quantity:    1,
			VATRate:     23.0,
			Gwarancja:   "24 mies.",
			Description: "Szczegółowa specyfikacja techniczna obejmująca konfigurację sprzętową, instalację w szafie RACK oraz testy odbiorowe.\nTermin realizacji: 14 dni roboczych od złożenia zamówienia.",
			Link:        "https://hidden.example/item/" + strconv.Itoa(i),
		})
	}
	pdfBytes, err := Render(Document{
		Layout:     LayoutModern,
		Localizer:  i18n.Default().Localizer("pl", time.UTC),
		Quote:      sampleQuote(56, 1, 23.0),
		Items:      many,
		Totals:     totals,
		VATRatePct: 23.0,
		Seller:     sampleSeller(),
	})
	if err != nil {
		t.Fatalf("Render multi-page descriptions: %v", err)
	}
	assertValidPDF(t, pdfBytes)
	if pages := countPDFPages(pdfBytes); pages < 2 {
		t.Errorf("expected >= 2 pages for 20 items with multi-line descriptions, got %d", pages)
	}
	if strings.Contains(extractPDFText(t, pdfBytes), "hidden.example") {
		t.Errorf("multi-page PDF leaked hidden link")
	}
}
