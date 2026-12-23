package importer

import (
	"bytes"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/xuri/excelize/v2"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
)

const (
	MaxExcelUploadBytes = 10 << 20 // 10 MB
	maxExcelUnzipBytes  = 32 << 20 // 32 MB unzip limit against ZIP bombs
	maxExcelXMLBytes    = 16 << 20 // 16 MB XML limit
	MaxImportRows       = 500
)

func resolveLocalizer(loc *i18n.Localizer) *i18n.Localizer {
	if loc != nil {
		return loc
	}
	return i18n.Default().Localizer(i18n.DefaultLang, nil)
}

type ImportedItem struct {
	RowNumber         int     `json:"row_number"`
	Name              string  `json:"name"`
	Description       string  `json:"description"`
	ValueNet          float64 `json:"value_net"`
	Quantity          int     `json:"quantity"`
	Markup            float64 `json:"markup"`
	Gwarancja         string  `json:"gwarancja"`
	Link              string  `json:"link"`
	Comments          string  `json:"comments"`
	UnitNetWithMarkup float64 `json:"unit_net_with_markup"`
	LineTotalNet      float64 `json:"line_total_net"`
	LineTotalGross    float64 `json:"line_total_gross"`
}

type SkippedRow struct {
	RowNumber int    `json:"row_number"`
	Name      string `json:"name,omitempty"`
	Reason    string `json:"reason"`
}

type SheetImportPreview struct {
	Name      string         `json:"name"`
	Layout    string         `json:"layout"` // "kalkulator", "table", or "none"
	Items     []ImportedItem `json:"items"`
	Skipped   []SkippedRow   `json:"skipped"`
	ItemCount int            `json:"item_count"`
}

type WorkbookImportPreview struct {
	Filename      string               `json:"filename"`
	SuggestedName string               `json:"suggested_name"`
	DefaultSheet  string               `json:"default_sheet"`
	VATRate       float64              `json:"vat_rate"`
	Sheets        []SheetImportPreview `json:"sheets"`
}

func ParseWorkbookForLocale(data []byte, filename string, vatRatePct float64, loc *i18n.Localizer) (*WorkbookImportPreview, error) {
	loc = resolveLocalizer(loc)
	if len(data) < 4 {
		return nil, fmt.Errorf("%s", loc.T("import.file_empty_or_corrupt"))
	}
	// Detect legacy binary Excel (.xls) OLE2 signature
	if data[0] == 0xD0 && data[1] == 0xCF && data[2] == 0x11 && data[3] == 0xE0 {
		return nil, fmt.Errorf("%s", loc.T("import.error_legacy_xls"))
	}
	// Validate OOXML ZIP signature (PK\x03\x04)
	if data[0] != 'P' || data[1] != 'K' || data[2] != 0x03 || data[3] != 0x04 {
		return nil, fmt.Errorf("%s", loc.T("import.file_invalid_excel"))
	}

	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		UnzipSizeLimit:    maxExcelUnzipBytes,
		UnzipXMLSizeLimit: maxExcelXMLBytes,
	})
	if err != nil {
		return nil, fmt.Errorf(loc.T("import.file_open_failed"), err)
	}
	defer func() { _ = f.Close() }()

	sheetNames := f.GetSheetList()
	if len(sheetNames) == 0 {
		return nil, fmt.Errorf("%s", loc.T("import.file_no_sheets"))
	}

	preview := &WorkbookImportPreview{
		Filename:      filepath.Base(filename),
		SuggestedName: suggestedQuoteNameFromFilename(filename),
		VATRate:       vatRatePct,
		Sheets:        make([]SheetImportPreview, 0, len(sheetNames)),
	}

	for _, sheetName := range sheetNames {
		sp, sheetErr := parseExcelSheet(f, sheetName, vatRatePct, loc)
		if sheetErr != nil {
			continue
		}
		preview.Sheets = append(preview.Sheets, sp)
	}

	if len(preview.Sheets) == 0 {
		return nil, fmt.Errorf("%s", loc.T("import.file_no_readable_sheets"))
	}

	// Pick default sheet: prefer "Kalkulator" with items, else first sheet with items, else first sheet.
	for _, sp := range preview.Sheets {
		if strings.EqualFold(strings.TrimSpace(sp.Name), "kalkulator") && sp.ItemCount > 0 {
			preview.DefaultSheet = sp.Name
			break
		}
	}
	if preview.DefaultSheet == "" {
		for _, sp := range preview.Sheets {
			if sp.ItemCount > 0 {
				preview.DefaultSheet = sp.Name
				break
			}
		}
	}
	if preview.DefaultSheet == "" {
		preview.DefaultSheet = preview.Sheets[0].Name
	}

	return preview, nil
}

func suggestedQuoteNameFromFilename(filename string) string {
	base := filepath.Base(strings.TrimSpace(filename))
	ext := filepath.Ext(base)
	name := strings.TrimSpace(strings.TrimSuffix(base, ext))
	return name
}

func parseExcelSheet(f *excelize.File, sheetName string, vatRatePct float64, loc *i18n.Localizer) (SheetImportPreview, error) {
	fmtRows, err := f.GetRows(sheetName)
	if err != nil {
		return SheetImportPreview{}, err
	}
	rawRows, err := f.GetRows(sheetName, excelize.Options{RawCellValue: true})
	if err != nil {
		rawRows = fmtRows
	}

	sp := SheetImportPreview{
		Name:    sheetName,
		Layout:  "none",
		Items:   []ImportedItem{},
		Skipped: []SkippedRow{},
	}

	if cols, dataStart, ok := detectKalkulatorLayout(fmtRows); ok {
		sp.Layout = "kalkulator"
		items, skipped := extractKalkulatorItems(f, sheetName, fmtRows, rawRows, cols, dataStart, vatRatePct, loc)
		sp.Items = items
		sp.Skipped = skipped
		sp.ItemCount = len(items)
		return sp, nil
	}

	if cols, dataStart, ok := detectTableLayout(fmtRows); ok {
		sp.Layout = "table"
		items, skipped := extractTableItems(f, sheetName, fmtRows, rawRows, cols, dataStart, vatRatePct, loc)
		sp.Items = items
		sp.Skipped = skipped
		sp.ItemCount = len(items)
		return sp, nil
	}

	return sp, nil
}

type kalkulatorCols struct {
	lp              int
	category        int
	name            int
	condition       int
	warranty        int
	link            int
	inputNet        int
	inputGross      int
	calcNet         int
	calcGross       int
	fixedNet        int
	fixedGross      int
	markup          int
	quantity        int
	discount        int
	clientUnitNet   int
	clientUnitGross int
	manualBuyNet    int
	manualBuyGross  int
}

func newKalkulatorCols() kalkulatorCols {
	return kalkulatorCols{
		lp: -1, category: -1, name: -1, condition: -1, warranty: -1, link: -1,
		inputNet: -1, inputGross: -1, calcNet: -1, calcGross: -1,
		fixedNet: -1, fixedGross: -1, markup: -1, quantity: -1, discount: -1,
		clientUnitNet: -1, clientUnitGross: -1, manualBuyNet: -1, manualBuyGross: -1,
	}
}

func normalizeHeader(s string) string {
	s = strings.ToLower(model.TrimPriceSpaces(s))
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func rowCell(rows [][]string, r, c int) string {
	if r < 0 || r >= len(rows) || c < 0 || c >= len(rows[r]) {
		return ""
	}
	return model.TrimPriceSpaces(rows[r][c])
}

func detectKalkulatorLayout(rows [][]string) (kalkulatorCols, int, bool) {
	maxScan := len(rows) - 3
	if maxScan > 10 {
		maxScan = 10
	}
	for r := 0; r <= maxScan; r++ {
		if r+2 >= len(rows) {
			break
		}
		topRow := rows[r]
		midRow := rows[r+1]
		botRow := rows[r+2]

		cols := newKalkulatorCols()

		for c, val := range topRow {
			h := normalizeHeader(val)
			switch {
			case h == "lp." || h == "lp":
				cols.lp = c
			case strings.Contains(h, "rodzaj"):
				cols.category = c
			case strings.Contains(h, "nazwa"):
				cols.name = c
			case h == "stan":
				cols.condition = c
			case strings.Contains(h, "gwarancj"):
				cols.warranty = c
			case strings.Contains(h, "link"):
				cols.link = c
			}
		}

		// Track group headers from middle row ("Cena Zakupu", "Cena ustalona")
		fixedGroupCol := -1
		for c, val := range midRow {
			h := normalizeHeader(val)
			if strings.Contains(h, "cena ustalona") {
				fixedGroupCol = c
			}
		}

		// Parse leaf headers from bottom row
		profitStartCol := -1
		for c, val := range topRow {
			if strings.Contains(normalizeHeader(val), "zarobek") {
				profitStartCol = c
				break
			}
		}

		valueBruttoCol := -1
		for c, val := range botRow {
			h := normalizeHeader(val)
			if h == "" {
				continue
			}
			inProfit := profitStartCol >= 0 && c >= profitStartCol
			if inProfit {
				continue
			}

			switch {
			case h == "podaj netto":
				cols.inputNet = c
			case h == "podaj brutto":
				cols.inputGross = c
			case h == "netto":
				if valueBruttoCol >= 0 && cols.manualBuyNet == -1 {
					cols.manualBuyNet = c
				} else if fixedGroupCol >= 0 && c >= fixedGroupCol && cols.fixedNet == -1 {
					cols.fixedNet = c
				} else if cols.calcNet == -1 {
					cols.calcNet = c
				} else if cols.fixedNet == -1 {
					cols.fixedNet = c
				}
			case h == "brutto":
				if valueBruttoCol >= 0 && cols.manualBuyGross == -1 {
					cols.manualBuyGross = c
				} else if fixedGroupCol >= 0 && c >= fixedGroupCol && cols.fixedGross == -1 {
					cols.fixedGross = c
				} else if cols.calcGross == -1 {
					cols.calcGross = c
				} else if cols.fixedGross == -1 {
					cols.fixedGross = c
				}
			case strings.HasPrefix(h, "marża") || strings.HasPrefix(h, "marza"):
				if cols.markup == -1 {
					cols.markup = c
				}
			case strings.HasPrefix(h, "ilość") || strings.HasPrefix(h, "ilosc"):
				if cols.quantity == -1 {
					cols.quantity = c
				}
			case strings.HasPrefix(h, "rabat"):
				if cols.discount == -1 {
					cols.discount = c
				}
			case strings.Contains(h, "cena") && strings.Contains(h, "netto"):
				if cols.clientUnitNet == -1 {
					cols.clientUnitNet = c
				}
			case strings.Contains(h, "cena") && strings.Contains(h, "brutto"):
				if cols.clientUnitGross == -1 {
					cols.clientUnitGross = c
				}
			case strings.Contains(h, "wartość") && strings.Contains(h, "brutto"):
				valueBruttoCol = c
			}
		}

		// Must have Name column plus Kalkulator-specific purchase price inputs/calc columns
		hasKalkulatorPrices := (cols.inputNet >= 0 || cols.inputGross >= 0) && (cols.calcNet >= 0 || cols.markup >= 0)
		if cols.name >= 0 && hasKalkulatorPrices {
			return cols, r + 3, true
		}
	}

	return kalkulatorCols{}, 0, false
}

func hasWord(s, word string) bool {
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if f == word {
			return true
		}
	}
	return false
}

func isSummaryOrFooterMarker(s string) bool {
	h := normalizeHeader(s)
	if h == "" {
		return false
	}
	markers := []string{
		"razem",
		"suma",
		"podsumowanie",
		"łącznie",
		"lacznie",
		"total",
		"subtotal",
		"grand total",
		"summary",
		"linki do ofert",
		"nr. oferty",
		"nr oferty",
		"w przypadku ceny ustalonej",
	}
	for _, m := range markers {
		if h == m || strings.HasPrefix(h, m+" ") || strings.HasPrefix(h, m+":") {
			return true
		}
	}
	return false
}

func cleanExcelText(s string) string {
	s = model.TrimPriceSpaces(s)
	// Excel formulas referencing blank cells evaluate to "0" (or "0.00")
	if s == "0" {
		return ""
	}
	return s
}

func parseExcelAmount(fmtRows, rawRows [][]string, r, c int) (float64, bool) {
	if c < 0 {
		return 0, false
	}
	raw := rowCell(rawRows, r, c)
	formatted := rowCell(fmtRows, r, c)
	if raw == "" && formatted == "" {
		return 0, false
	}
	// Prefer raw numeric value when it parses directly as a plain float (avoids locale grouping issues)
	if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v, true
		}
		if v, err := model.ParsePrice(raw); err == nil {
			return v, true
		}
	}
	if formatted != "" {
		if v, err := model.ParsePrice(formatted); err == nil {
			return v, true
		}
	}
	return 0, false
}

func parseExcelPercent(fmtRows, rawRows [][]string, r, c int) (float64, bool) {
	if c < 0 {
		return 0, false
	}
	raw := rowCell(rawRows, r, c)
	formatted := rowCell(fmtRows, r, c)
	if raw == "" && formatted == "" {
		return 0, false
	}

	// If formatted string explicitly ends with "%", Excel formatted a fraction (e.g. 0.07 -> "7.00%").
	if strings.Contains(formatted, "%") {
		if raw != "" {
			if v, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
				return v * 100.0, true
			}
		}
		stripped := strings.ReplaceAll(formatted, "%", "")
		if v, err := model.ParsePrice(stripped); err == nil {
			return v, true
		}
	}

	if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v, true
		}
		stripped := strings.ReplaceAll(raw, "%", "")
		if v, err := model.ParsePrice(stripped); err == nil {
			return v, true
		}
	}

	if formatted != "" {
		if v, err := model.ParsePrice(formatted); err == nil {
			return v, true
		}
	}

	return 0, false
}

func parseExcelQuantity(fmtRows, rawRows [][]string, r, c int) (int, bool, error) {
	if c < 0 {
		return 1, false, nil
	}
	raw := rowCell(rawRows, r, c)
	formatted := rowCell(fmtRows, r, c)
	if raw == "" && formatted == "" {
		return 1, false, nil
	}

	parseQtyStr := func(s string) (int, error) {
		s = strings.ToLower(model.TrimPriceSpaces(s))
		for _, suffix := range []string{"szt.", "szt", "pcs.", "pcs", "kpl.", "kpl", "op.", "op"} {
			if strings.HasSuffix(s, suffix) {
				s = model.TrimPriceSpaces(strings.TrimSuffix(s, suffix))
				break
			}
		}
		if s == "" {
			return 0, fmt.Errorf("pusta ilość")
		}
		if iv, err := strconv.Atoi(s); err == nil {
			return iv, nil
		}
		fv, err := model.ParsePrice(s)
		if err != nil {
			return 0, err
		}
		rounded := math.Round(fv)
		if math.Abs(fv-rounded) > 1e-6 {
			return 0, fmt.Errorf("ilość nie jest liczbą całkowitą")
		}
		return int(rounded), nil
	}

	if raw != "" {
		if q, err := parseQtyStr(raw); err == nil {
			return q, true, nil
		}
	}
	if formatted != "" {
		if q, err := parseQtyStr(formatted); err == nil {
			return q, true, nil
		}
	}
	return 0, true, fmt.Errorf("nieprawidłowa ilość: %q", formatted)
}

func buildComments(loc *i18n.Localizer, category, condition, link, comment string) string {
	var parts []string
	if category != "" {
		parts = append(parts, loc.T("import.comment_category")+category)
	}
	if condition != "" {
		parts = append(parts, loc.T("import.comment_condition")+condition)
	}
	if link != "" {
		parts = append(parts, loc.T("import.comment_link")+link)
	}
	if comment != "" {
		parts = append(parts, comment)
	}
	return strings.Join(parts, " | ")
}

func cellHyperlinkOrText(f *excelize.File, sheetName string, fmtRows [][]string, r, c int) string {
	if c < 0 {
		return ""
	}
	text := cleanExcelText(rowCell(fmtRows, r, c))
	if cellName, err := excelize.CoordinatesToCellName(c+1, r+1); err == nil {
		if hasLink, target, err := f.GetCellHyperLink(sheetName, cellName); err == nil && hasLink && strings.TrimSpace(target) != "" {
			target = strings.TrimSpace(target)
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
				return target
			}
		}
	}
	return text
}

func computePreviewTotals(item *ImportedItem, vatRatePct float64) {
	item.ValueNet = math.Round(item.ValueNet*100) / 100
	item.Markup = math.Round(item.Markup*100) / 100
	dr := model.DisplayRecord{
		Value:    item.ValueNet,
		Quantity: item.Quantity,
		Markup:   item.Markup,
		VATRate:  vatRatePct,
	}
	item.UnitNetWithMarkup = dr.UnitValueWithMarkup()
	item.LineTotalNet = dr.LineTotalValueWithMarkup()
	item.LineTotalGross = dr.LineTotalValueWithVAT()
}

func extractKalkulatorItems(
	f *excelize.File,
	sheetName string,
	fmtRows, rawRows [][]string,
	cols kalkulatorCols,
	dataStart int,
	vatRatePct float64,
	loc *i18n.Localizer,
) ([]ImportedItem, []SkippedRow) {
	vatFrac := vatRatePct / 100.0
	items := []ImportedItem{}
	skipped := []SkippedRow{}

	for r := dataStart; r < len(fmtRows); r++ {
		if len(items) >= MaxImportRows {
			skipped = append(skipped, SkippedRow{
				RowNumber: r + 1,
				Reason:    loc.Tf("import.skip_limit", MaxImportRows),
			})
			break
		}

		lpText := rowCell(fmtRows, r, cols.lp)
		name := cleanExcelText(rowCell(fmtRows, r, cols.name))
		category := cleanExcelText(rowCell(fmtRows, r, cols.category))

		// Stop scanning when we hit footer/auxiliary sections below the items table
		if isSummaryOrFooterMarker(lpText) || isSummaryOrFooterMarker(category) || isSummaryOrFooterMarker(name) {
			break
		}

		// Read purchase inputs & calculated cells
		inputNet, _ := parseExcelAmount(fmtRows, rawRows, r, cols.inputNet)
		inputGross, _ := parseExcelAmount(fmtRows, rawRows, r, cols.inputGross)
		calcNet, _ := parseExcelAmount(fmtRows, rawRows, r, cols.calcNet)
		calcGross, _ := parseExcelAmount(fmtRows, rawRows, r, cols.calcGross)
		fixedNet, _ := parseExcelAmount(fmtRows, rawRows, r, cols.fixedNet)
		fixedGross, _ := parseExcelAmount(fmtRows, rawRows, r, cols.fixedGross)
		clientUnitNet, _ := parseExcelAmount(fmtRows, rawRows, r, cols.clientUnitNet)
		clientUnitGross, _ := parseExcelAmount(fmtRows, rawRows, r, cols.clientUnitGross)
		manualBuyNet, _ := parseExcelAmount(fmtRows, rawRows, r, cols.manualBuyNet)
		manualBuyGross, _ := parseExcelAmount(fmtRows, rawRows, r, cols.manualBuyGross)

		buyNet := 0.0
		if inputNet > 0 || inputGross > 0 {
			buyNet = inputNet + inputGross/(1+vatFrac)
		} else if calcNet > 0 {
			buyNet = calcNet
		} else if calcGross > 0 {
			buyNet = calcGross / (1 + vatFrac)
		}

		fixedClientNet := 0.0
		if fixedNet > 0 || fixedGross > 0 {
			fixedClientNet = fixedNet + fixedGross/(1+vatFrac)
		}

		manualBuy := 0.0
		if manualBuyNet > 0 || manualBuyGross > 0 {
			manualBuy = manualBuyNet + manualBuyGross/(1+vatFrac)
		}

		hasAnyPrice := buyNet > 0 || fixedClientNet > 0 || clientUnitNet > 0 || clientUnitGross > 0

		// Silently skip unused template rows (empty name and zero prices)
		if name == "" && category == "" && !hasAnyPrice {
			continue
		}
		if name == "" && category != "" {
			name = category
			category = ""
		}
		if name == "" {
			skipped = append(skipped, SkippedRow{
				RowNumber: r + 1,
				Reason:    loc.T("import.skip_missing_name"),
			})
			continue
		}

		markupPct, _ := parseExcelPercent(fmtRows, rawRows, r, cols.markup)
		if markupPct < 0 {
			markupPct = 0
		}

		discountPct, _ := parseExcelPercent(fmtRows, rawRows, r, cols.discount)
		discountFrac := 0.0
		if discountPct > 0 && discountPct < 100 {
			discountFrac = discountPct / 100.0
		}

		var valueNet, finalMarkup float64
		switch {
		case buyNet > 0:
			valueNet = buyNet
			finalMarkup = markupPct
			if fixedClientNet > 0 {
				targetNet := buyNet*(1+finalMarkup/100.0) + fixedClientNet
				finalMarkup = ((targetNet / buyNet) - 1) * 100.0
			}
			if discountFrac > 0 {
				effMult := (1 + finalMarkup/100.0) * (1 - discountFrac)
				if effMult >= 1 {
					finalMarkup = (effMult - 1) * 100.0
				} else {
					valueNet = buyNet * effMult
					finalMarkup = 0
				}
			}
		case fixedClientNet > 0:
			targetNet := fixedClientNet * (1 - discountFrac)
			if manualBuy > 0 && targetNet >= manualBuy {
				valueNet = manualBuy
				finalMarkup = ((targetNet / manualBuy) - 1) * 100.0
			} else {
				valueNet = targetNet
				finalMarkup = 0
			}
		case clientUnitNet > 0:
			valueNet = clientUnitNet * (1 - discountFrac)
			finalMarkup = 0
		case clientUnitGross > 0:
			valueNet = (clientUnitGross / (1 + vatFrac)) * (1 - discountFrac)
			finalMarkup = 0
		}

		if valueNet <= 0 || math.Round(valueNet*100) < 1 {
			skipped = append(skipped, SkippedRow{
				RowNumber: r + 1,
				Name:      name,
				Reason:    loc.T("import.skip_no_positive_price"),
			})
			continue
		}

		qty, _, qtyErr := parseExcelQuantity(fmtRows, rawRows, r, cols.quantity)
		if qtyErr != nil || qty <= 0 {
			skipped = append(skipped, SkippedRow{
				RowNumber: r + 1,
				Name:      name,
				Reason:    loc.T("import.skip_invalid_qty"),
			})
			continue
		}

		condition := cleanExcelText(rowCell(fmtRows, r, cols.condition))
		warranty := cleanExcelText(rowCell(fmtRows, r, cols.warranty))
		rawLink := cellHyperlinkOrText(f, sheetName, fmtRows, r, cols.link)
		link, commentLink := splitNormalizedLink(rawLink)
		comments := buildComments(loc, category, condition, commentLink, "")

		item := ImportedItem{
			RowNumber: r + 1,
			Name:      name,
			ValueNet:  valueNet,
			Quantity:  qty,
			Markup:    finalMarkup,
			Gwarancja: warranty,
			Link:      link,
			Comments:  comments,
		}
		computePreviewTotals(&item, vatRatePct)
		items = append(items, item)
	}

	return items, skipped
}

func splitNormalizedLink(raw string) (normalizedLink string, commentFallback string) {
	if raw == "" {
		return "", ""
	}
	if norm, err := model.NormalizeItemLink(raw); err == nil && norm != "" {
		return norm, ""
	}
	return "", raw
}

type tableCols struct {
	name        int
	description int
	netPrice    int
	grossPrice  int
	quantity    int
	markup      int
	discount    int
	warranty    int
	comments    int
	category    int
	condition   int
	link        int
}

func newTableCols() tableCols {
	return tableCols{
		name: -1, description: -1, netPrice: -1, grossPrice: -1, quantity: -1,
		markup: -1, discount: -1, warranty: -1, comments: -1,
		category: -1, condition: -1, link: -1,
	}
}

func detectTableLayout(rows [][]string) (tableCols, int, bool) {
	maxScan := len(rows)
	if maxScan > 15 {
		maxScan = 15
	}

	for r := 0; r < maxScan; r++ {
		cols := newTableCols()
		genericPriceCol := -1
		totalNetCol := -1
		totalGrossCol := -1

		for c, val := range rows[r] {
			h := normalizeHeader(val)
			if h == "" {
				continue
			}

			switch {
			case h == "nazwa" || strings.HasPrefix(h, "nazwa ") || h == "produkt" || h == "towar" || h == "usługa" || h == "usluga" || h == "name" || h == "item" || strings.HasPrefix(h, "item name") || h == "product" || h == "product name" || h == "service":
				if cols.name == -1 {
					cols.name = c
				}
			case h == "opis" || h == "opis pozycji" || h == "opis produktu" || h == "description" || h == "item description":
				if cols.description == -1 {
					cols.description = c
				}
			case strings.HasPrefix(h, "item "):
				if cols.name == -1 {
					cols.name = c
				}
			case (strings.Contains(h, "netto") && (strings.Contains(h, "jdn") || strings.Contains(h, "jedn") || strings.Contains(h, "cena") || h == "netto" || h == "value_net")) ||
				h == "net price" || h == "unit net" || h == "unit net price" || h == "net" || (hasWord(h, "net") && (hasWord(h, "price") || hasWord(h, "unit") || hasWord(h, "cost"))):
				if cols.netPrice == -1 {
					cols.netPrice = c
				}
			case (strings.Contains(h, "brutto") && (strings.Contains(h, "jdn") || strings.Contains(h, "jedn") || strings.Contains(h, "cena") || h == "brutto" || h == "value_gross")) ||
				h == "gross price" || h == "unit gross" || h == "unit gross price" || h == "gross" || (hasWord(h, "gross") && (hasWord(h, "price") || hasWord(h, "unit"))):
				if cols.grossPrice == -1 {
					cols.grossPrice = c
				}
			case (strings.Contains(h, "wartość") && strings.Contains(h, "netto")) || (hasWord(h, "total") && hasWord(h, "net")):
				if totalNetCol == -1 {
					totalNetCol = c
				}
			case (strings.Contains(h, "wartość") && strings.Contains(h, "brutto")) || (hasWord(h, "total") && hasWord(h, "gross")):
				if totalGrossCol == -1 {
					totalGrossCol = c
				}
			case h == "cena" || h == "price" || h == "kwota":
				if genericPriceCol == -1 {
					genericPriceCol = c
				}
			case strings.HasPrefix(h, "ilość") || strings.HasPrefix(h, "ilosc") || h == "szt" || h == "szt." || h == "qty" || h == "quantity":
				if cols.quantity == -1 {
					cols.quantity = c
				}
			case strings.HasPrefix(h, "marża") || strings.HasPrefix(h, "marza") || strings.HasPrefix(h, "markup") || strings.HasPrefix(h, "narzut"):
				if cols.markup == -1 {
					cols.markup = c
				}
			case strings.HasPrefix(h, "rabat") || strings.HasPrefix(h, "discount"):
				if cols.discount == -1 {
					cols.discount = c
				}
			case strings.Contains(h, "gwarancj") || strings.Contains(h, "warranty"):
				if cols.warranty == -1 {
					cols.warranty = c
				}
			case strings.Contains(h, "komentarz") || strings.Contains(h, "uwag") || h == "notatka" || h == "comment" || h == "note" || h == "comments" || h == "notes":
				if cols.comments == -1 {
					cols.comments = c
				}
			case strings.Contains(h, "rodzaj") || h == "kategoria" || h == "category" || h == "type":
				if cols.category == -1 {
					cols.category = c
				}
			case h == "stan" || h == "condition":
				if cols.condition == -1 {
					cols.condition = c
				}
			case strings.Contains(h, "link"):
				if cols.link == -1 {
					cols.link = c
				}
			}
		}

		if cols.name == -1 && cols.description >= 0 {
			cols.name = cols.description
			cols.description = -1
		}
		if cols.netPrice == -1 && genericPriceCol >= 0 {
			cols.netPrice = genericPriceCol
		}
		if cols.netPrice == -1 && cols.grossPrice == -1 {
			if totalNetCol >= 0 {
				cols.netPrice = totalNetCol
			}
			if totalGrossCol >= 0 {
				cols.grossPrice = totalGrossCol
			}
		}

		if cols.name >= 0 && (cols.netPrice >= 0 || cols.grossPrice >= 0) {
			return cols, r + 1, true
		}
	}

	return tableCols{}, 0, false
}

func extractTableItems(
	f *excelize.File,
	sheetName string,
	fmtRows, rawRows [][]string,
	cols tableCols,
	dataStart int,
	vatRatePct float64,
	loc *i18n.Localizer,
) ([]ImportedItem, []SkippedRow) {
	vatFrac := vatRatePct / 100.0
	items := []ImportedItem{}
	skipped := []SkippedRow{}

	for r := dataStart; r < len(fmtRows); r++ {
		if len(items) >= MaxImportRows {
			skipped = append(skipped, SkippedRow{
				RowNumber: r + 1,
				Reason:    loc.Tf("import.skip_limit", MaxImportRows),
			})
			break
		}

		// Skip summary/total rows anywhere in the first columns
		isSummary := false
		for c := 0; c < len(fmtRows[r]) && c <= 10; c++ {
			if isSummaryOrFooterMarker(rowCell(fmtRows, r, c)) {
				isSummary = true
				break
			}
		}
		if isSummary {
			continue
		}

		name := cleanExcelText(rowCell(fmtRows, r, cols.name))
		category := cleanExcelText(rowCell(fmtRows, r, cols.category))
		netVal, hasNet := parseExcelAmount(fmtRows, rawRows, r, cols.netPrice)
		grossVal, hasGross := parseExcelAmount(fmtRows, rawRows, r, cols.grossPrice)

		hasPositivePrice := (hasNet && netVal > 0) || (hasGross && grossVal > 0)

		// Silently skip empty / formula-zero template rows
		if name == "" && category == "" && !hasPositivePrice {
			continue
		}
		if name == "" && category != "" {
			name = category
			category = ""
		}
		if name == "" {
			skipped = append(skipped, SkippedRow{
				RowNumber: r + 1,
				Reason:    loc.T("import.skip_missing_name"),
			})
			continue
		}

		var valueNet float64
		if hasNet && netVal > 0 {
			valueNet = netVal
		} else if hasGross && grossVal > 0 {
			valueNet = grossVal / (1 + vatFrac)
		}

		markupPct, _ := parseExcelPercent(fmtRows, rawRows, r, cols.markup)
		if markupPct < 0 {
			markupPct = 0
		}

		discountPct, _ := parseExcelPercent(fmtRows, rawRows, r, cols.discount)
		if discountPct > 0 && discountPct < 100 {
			effMult := (1 + markupPct/100.0) * (1 - discountPct/100.0)
			if effMult >= 1 {
				markupPct = (effMult - 1) * 100.0
			} else {
				valueNet = valueNet * effMult
				markupPct = 0
			}
		}

		if valueNet <= 0 || math.Round(valueNet*100) < 1 {
			skipped = append(skipped, SkippedRow{
				RowNumber: r + 1,
				Name:      name,
				Reason:    loc.T("import.skip_no_positive_price"),
			})
			continue
		}

		qty, _, qtyErr := parseExcelQuantity(fmtRows, rawRows, r, cols.quantity)
		if qtyErr != nil || qty <= 0 {
			skipped = append(skipped, SkippedRow{
				RowNumber: r + 1,
				Name:      name,
				Reason:    loc.T("import.skip_invalid_qty"),
			})
			continue
		}

		description := model.NormalizeItemDescription(cleanExcelText(rowCell(fmtRows, r, cols.description)))
		condition := cleanExcelText(rowCell(fmtRows, r, cols.condition))
		warranty := cleanExcelText(rowCell(fmtRows, r, cols.warranty))
		rawLink := cellHyperlinkOrText(f, sheetName, fmtRows, r, cols.link)
		link, commentLink := splitNormalizedLink(rawLink)
		commentText := cleanExcelText(rowCell(fmtRows, r, cols.comments))
		comments := buildComments(loc, category, condition, commentLink, commentText)

		item := ImportedItem{
			RowNumber:   r + 1,
			Name:        name,
			Description: description,
			ValueNet:    valueNet,
			Quantity:    qty,
			Markup:      markupPct,
			Gwarancja:   warranty,
			Link:        link,
			Comments:    comments,
		}
		computePreviewTotals(&item, vatRatePct)
		items = append(items, item)
	}

	return items, skipped
}

func GenerateTemplateForLocale(loc *i18n.Localizer) ([]byte, error) {
	loc = resolveLocalizer(loc)
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	sheet := loc.T("import.template_sheet")
	defaultSheet := f.GetSheetName(0)
	if err := f.SetSheetName(defaultSheet, sheet); err != nil {
		return nil, err
	}

	headers := []string{
		loc.T("import.template_col_name"),
		loc.T("import.template_col_description"),
		loc.T("import.template_col_net"),
		loc.T("import.template_col_gross"),
		loc.T("import.template_col_qty"),
		loc.T("import.template_col_markup"),
		loc.T("import.template_col_warranty"),
		loc.T("import.template_col_link"),
		loc.T("import.template_col_comments"),
	}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#007BFF"}, Pattern: 1},
	})
	if err == nil {
		_ = f.SetCellStyle(sheet, "A1", "I1", headerStyle)
	}

	// Example row
	_ = f.SetCellValue(sheet, "A2", loc.T("import.template_sample_name"))
	_ = f.SetCellValue(sheet, "B2", loc.T("import.template_sample_description"))
	_ = f.SetCellValue(sheet, "C2", 12500.00)
	_ = f.SetCellValue(sheet, "D2", "")
	_ = f.SetCellValue(sheet, "E2", 1)
	_ = f.SetCellValue(sheet, "F2", 10.0)
	_ = f.SetCellValue(sheet, "G2", loc.T("import.template_sample_warranty"))
	_ = f.SetCellValue(sheet, "H2", loc.T("import.template_sample_link"))
	_ = f.SetCellValue(sheet, "I2", loc.T("import.template_sample_comments"))

	widths := map[string]float64{
		"A": 28, "B": 40, "C": 14, "D": 14, "E": 10, "F": 12, "G": 14, "H": 28, "I": 28,
	}
	for col, w := range widths {
		_ = f.SetColWidth(sheet, col, col, w)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func SanitizeField(s string, maxRunes int) string {
	s = strings.TrimFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.Is(unicode.Zs, r)
	})
	runes := []rune(s)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return s
}
