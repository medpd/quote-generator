package exporter

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
)

// SellerInfo holds the issuing company details and document terms included on the summary sheet.
type SellerInfo struct {
	Name           string
	Address        string
	Email          string
	Phone          string
	VatID          string
	Footer         string
	PaymentDetails string
}

// QuoteDocument contains all inputs required to render a single quote Excel workbook without HTTP or DB access.
type QuoteDocument struct {
	Localizer        *i18n.Localizer
	Quote            *model.Quote
	RequestedVersion int
	Items            []model.DisplayRecord
	Totals           model.Totals
	VATRatePct       float64 // Percentage value such as 23.0 (not 0.23).
	Seller           SellerInfo
	ExportedAt       time.Time
}

func (d QuoteDocument) localizer() *i18n.Localizer {
	if d.Localizer != nil {
		return d.Localizer
	}
	return i18n.Default().Localizer(i18n.DefaultLang, time.UTC)
}

func quoteFormulaSheet(name string) string {
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func moneyNumFmt(loc *i18n.Localizer) string {
	f := loc.Format()
	code := strings.ReplaceAll(strings.TrimSpace(f.CurrencyCode), `"`, "")
	if code == "" {
		return `#,##0.00`
	}
	if f.CurrencyPosition == "prefix" {
		return fmt.Sprintf(`"%s "#,##0.00`, code)
	}
	return fmt.Sprintf(`#,##0.00 "%s"`, code)
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

type sheetStyles struct {
	header          int
	text            int
	link            int
	intCell         int
	posCell         int
	pctPoints       int
	money           int
	totalLabel      int
	totalInt        int
	totalMoney      int
	summaryTitle    int
	summarySection  int
	summaryLabel    int
	summaryText     int
	summaryInt      int
	summaryMoney    int
	summaryVATRate  int
	summaryGrossLbl int
	summaryGrossVal int
}

func createStyles(f *excelize.File, moneyFmt string) (sheetStyles, error) {
	var s sheetStyles
	var err error

	topWrap := &excelize.Alignment{Vertical: "top", WrapText: true}
	topRight := &excelize.Alignment{Horizontal: "right", Vertical: "top"}
	topCenter := &excelize.Alignment{Horizontal: "center", Vertical: "top"}
	totalBorder := []excelize.Border{
		{Type: "top", Color: "#9CA3AF", Style: 1},
		{Type: "bottom", Color: "#9CA3AF", Style: 6},
	}
	totalFill := excelize.Fill{Type: "pattern", Color: []string{"#F3F4F6"}, Pattern: 1}
	grossFill := excelize.Fill{Type: "pattern", Color: []string{"#ECFDF5"}, Pattern: 1}

	intFmt := "#,##0"
	posFmt := "0"
	pctFmt := "0.00"

	s.header, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#007BFF"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	if err != nil {
		return s, err
	}
	s.text, err = f.NewStyle(&excelize.Style{
		Alignment: topWrap,
	})
	if err != nil {
		return s, err
	}
	s.link, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Color: "#007BFF", Underline: "single"},
		Alignment: topWrap,
	})
	if err != nil {
		return s, err
	}
	s.intCell, err = f.NewStyle(&excelize.Style{
		CustomNumFmt: &intFmt,
		Alignment:    topRight,
	})
	if err != nil {
		return s, err
	}
	s.posCell, err = f.NewStyle(&excelize.Style{
		CustomNumFmt: &posFmt,
		Alignment:    topCenter,
	})
	if err != nil {
		return s, err
	}
	s.pctPoints, err = f.NewStyle(&excelize.Style{
		CustomNumFmt: &pctFmt,
		Alignment:    topRight,
	})
	if err != nil {
		return s, err
	}
	s.money, err = f.NewStyle(&excelize.Style{
		CustomNumFmt: &moneyFmt,
		Alignment:    topRight,
	})
	if err != nil {
		return s, err
	}
	s.totalLabel, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      totalFill,
		Border:    totalBorder,
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return s, err
	}
	s.totalInt, err = f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true},
		Fill:         totalFill,
		Border:       totalBorder,
		CustomNumFmt: &intFmt,
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	if err != nil {
		return s, err
	}
	s.totalMoney, err = f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true},
		Fill:         totalFill,
		Border:       totalBorder,
		CustomNumFmt: &moneyFmt,
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	if err != nil {
		return s, err
	}
	s.summaryTitle, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14, Color: "#FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#007BFF"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", Indent: 1},
	})
	if err != nil {
		return s, err
	}
	s.summarySection, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#1F2937"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#EFF6FF"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center", Indent: 1},
	})
	if err != nil {
		return s, err
	}
	s.summaryLabel, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#374151"},
		Alignment: topWrap,
	})
	if err != nil {
		return s, err
	}
	s.summaryText, err = f.NewStyle(&excelize.Style{
		Alignment: topWrap,
	})
	if err != nil {
		return s, err
	}
	s.summaryInt, err = f.NewStyle(&excelize.Style{
		CustomNumFmt: &intFmt,
		Alignment:    topRight,
	})
	if err != nil {
		return s, err
	}
	s.summaryMoney, err = f.NewStyle(&excelize.Style{
		CustomNumFmt: &moneyFmt,
		Alignment:    topRight,
	})
	if err != nil {
		return s, err
	}
	s.summaryVATRate, err = f.NewStyle(&excelize.Style{
		NumFmt:    0, // General format avoids trailing dot from "0.##" on integers like 23.
		Alignment: topRight,
	})
	if err != nil {
		return s, err
	}
	s.summaryGrossLbl, err = f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#065F46"},
		Fill:      grossFill,
		Border:    totalBorder,
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return s, err
	}
	s.summaryGrossVal, err = f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Color: "#065F46"},
		Fill:         grossFill,
		Border:       totalBorder,
		CustomNumFmt: &moneyFmt,
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	return s, err
}

// RenderQuoteExcel builds a formula-driven two-sheet .xlsx workbook for a single quote.
// Sheet 1 uses column headers recognized directly by internal/importer for lossless round-trip import.
func RenderQuoteExcel(doc QuoteDocument) ([]byte, error) {
	loc := doc.localizer()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	itemsSheet := loc.T("import.template_sheet")
	defaultSheet := f.GetSheetName(0)
	if err := f.SetSheetName(defaultSheet, itemsSheet); err != nil {
		return nil, fmt.Errorf("rename items sheet: %w", err)
	}

	summarySheet := loc.T("export_excel.summary_sheet")
	if _, err := f.NewSheet(summarySheet); err != nil {
		return nil, fmt.Errorf("create summary sheet: %w", err)
	}
	f.SetActiveSheet(0)

	quoteName := ""
	if doc.Quote != nil {
		quoteName = doc.Quote.Name
	}
	_ = f.SetDocProps(&excelize.DocProperties{
		Title:   quoteName,
		Creator: loc.T("app.name"),
	})

	styles, err := createStyles(f, moneyNumFmt(loc))
	if err != nil {
		return nil, fmt.Errorf("create styles: %w", err)
	}

	if err := writeItemsSheet(f, loc, itemsSheet, summarySheet, doc, styles); err != nil {
		return nil, fmt.Errorf("write items sheet: %w", err)
	}
	if err := writeSummarySheet(f, loc, itemsSheet, summarySheet, doc, styles); err != nil {
		return nil, fmt.Errorf("write summary sheet: %w", err)
	}

	fullCalcOnLoad := true
	if err := f.SetCalcProps(&excelize.CalcPropsOptions{
		FullCalcOnLoad: &fullCalcOnLoad,
	}); err != nil {
		return nil, fmt.Errorf("set calc props: %w", err)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write workbook buffer: %w", err)
	}
	return buf.Bytes(), nil
}

func writeItemsSheet(f *excelize.File, loc *i18n.Localizer, itemsSheet, summarySheet string, doc QuoteDocument, s sheetStyles) error {
	headers := []string{
		loc.T("export_excel.col_pos"),
		loc.T("import.template_col_name"),
		loc.T("import.template_col_description"),
		loc.T("import.template_col_net"),
		loc.T("import.template_col_gross"),
		loc.T("import.template_col_qty"),
		loc.T("import.template_col_markup"),
		loc.T("export_excel.col_client_unit_net"),
		loc.T("export_excel.col_client_unit_gross"),
		loc.T("export_excel.col_line_net"),
		loc.T("export_excel.col_line_gross"),
		loc.T("import.template_col_warranty"),
		loc.T("import.template_col_link"),
		loc.T("import.template_col_comments"),
	}
	for i, h := range headers {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return err
		}
		if err := f.SetCellStr(itemsSheet, cell, h); err != nil {
			return err
		}
	}
	if err := f.SetCellStyle(itemsSheet, "A1", "N1", s.header); err != nil {
		return err
	}
	if err := f.SetRowHeight(itemsSheet, 1, 26); err != nil {
		return err
	}
	if err := f.SetPanes(itemsSheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	}); err != nil {
		return err
	}

	vatRef := quoteFormulaSheet(summarySheet) + "!$B$8"

	for i, item := range doc.Items {
		r := i + 2
		posCell := fmt.Sprintf("A%d", r)
		nameCell := fmt.Sprintf("B%d", r)
		descCell := fmt.Sprintf("C%d", r)
		netCell := fmt.Sprintf("D%d", r)
		grossCell := fmt.Sprintf("E%d", r)
		qtyCell := fmt.Sprintf("F%d", r)
		markupCell := fmt.Sprintf("G%d", r)
		cliNetCell := fmt.Sprintf("H%d", r)
		cliGrossCell := fmt.Sprintf("I%d", r)
		lineNetCell := fmt.Sprintf("J%d", r)
		lineGrossCell := fmt.Sprintf("K%d", r)
		warCell := fmt.Sprintf("L%d", r)
		linkCell := fmt.Sprintf("M%d", r)
		commCell := fmt.Sprintf("N%d", r)

		if err := f.SetCellValue(itemsSheet, posCell, i+1); err != nil {
			return err
		}
		if err := f.SetCellStr(itemsSheet, nameCell, item.Name); err != nil {
			return err
		}
		if err := f.SetCellStr(itemsSheet, descCell, item.Description); err != nil {
			return err
		}
		if err := f.SetCellValue(itemsSheet, netCell, round2(item.Value)); err != nil {
			return err
		}
		if err := f.SetCellFormula(itemsSheet, grossCell, fmt.Sprintf("ROUND(D%d*(1+%s/100),2)", r, vatRef)); err != nil {
			return err
		}
		if err := f.SetCellValue(itemsSheet, qtyCell, item.Quantity); err != nil {
			return err
		}
		if err := f.SetCellValue(itemsSheet, markupCell, round2(item.Markup)); err != nil {
			return err
		}
		if err := f.SetCellFormula(itemsSheet, cliNetCell, fmt.Sprintf("ROUND(D%d*(1+G%d/100),2)", r, r)); err != nil {
			return err
		}
		if err := f.SetCellFormula(itemsSheet, cliGrossCell, fmt.Sprintf("ROUND(H%d*(1+%s/100),2)", r, vatRef)); err != nil {
			return err
		}
		if err := f.SetCellFormula(itemsSheet, lineNetCell, fmt.Sprintf("ROUND(H%d*F%d,2)", r, r)); err != nil {
			return err
		}
		if err := f.SetCellFormula(itemsSheet, lineGrossCell, fmt.Sprintf("ROUND(J%d+ROUND(J%d*%s/100,2),2)", r, r, vatRef)); err != nil {
			return err
		}
		if err := f.SetCellStr(itemsSheet, warCell, item.Gwarancja); err != nil {
			return err
		}
		if err := f.SetCellStr(itemsSheet, linkCell, item.Link); err != nil {
			return err
		}
		linkStyle := s.text
		if safeLink := model.SafeItemLink(item.Link); safeLink != "" {
			if err := f.SetCellHyperLink(itemsSheet, linkCell, safeLink, "External"); err != nil {
				return err
			}
			linkStyle = s.link
		}
		if err := f.SetCellStr(itemsSheet, commCell, item.Comments); err != nil {
			return err
		}

		_ = f.SetCellStyle(itemsSheet, posCell, posCell, s.posCell)
		_ = f.SetCellStyle(itemsSheet, nameCell, descCell, s.text)
		_ = f.SetCellStyle(itemsSheet, netCell, grossCell, s.money)
		_ = f.SetCellStyle(itemsSheet, qtyCell, qtyCell, s.intCell)
		_ = f.SetCellStyle(itemsSheet, markupCell, markupCell, s.pctPoints)
		_ = f.SetCellStyle(itemsSheet, cliNetCell, lineGrossCell, s.money)
		_ = f.SetCellStyle(itemsSheet, warCell, warCell, s.text)
		_ = f.SetCellStyle(itemsSheet, linkCell, linkCell, linkStyle)
		_ = f.SetCellStyle(itemsSheet, commCell, commCell, s.text)
	}

	if len(doc.Items) > 0 {
		lastRow := len(doc.Items) + 1
		totRow := len(doc.Items) + 2
		startCell := fmt.Sprintf("A%d", totRow)
		endCell := fmt.Sprintf("N%d", totRow)
		if err := f.SetCellStyle(itemsSheet, startCell, endCell, s.totalLabel); err != nil {
			return err
		}
		if err := f.SetCellStr(itemsSheet, fmt.Sprintf("B%d", totRow), loc.T("export_excel.total_row_label")); err != nil {
			return err
		}
		qtyTotCell := fmt.Sprintf("F%d", totRow)
		netTotCell := fmt.Sprintf("J%d", totRow)
		grossTotCell := fmt.Sprintf("K%d", totRow)
		if err := f.SetCellFormula(itemsSheet, qtyTotCell, fmt.Sprintf("SUM(F2:F%d)", lastRow)); err != nil {
			return err
		}
		if err := f.SetCellFormula(itemsSheet, netTotCell, fmt.Sprintf("SUM(J2:J%d)", lastRow)); err != nil {
			return err
		}
		// Compute VAT from the summed net total to match model.Totals invoice-level rounding.
		if err := f.SetCellFormula(itemsSheet, grossTotCell, fmt.Sprintf("ROUND(J%d+ROUND(J%d*%s/100,2),2)", totRow, totRow, vatRef)); err != nil {
			return err
		}
		_ = f.SetCellStyle(itemsSheet, qtyTotCell, qtyTotCell, s.totalInt)
		_ = f.SetCellStyle(itemsSheet, netTotCell, grossTotCell, s.totalMoney)
		_ = f.SetRowHeight(itemsSheet, totRow, 22)
	}

	widths := map[string]float64{
		"A": 6, "B": 32, "C": 40, "D": 16, "E": 16, "F": 10, "G": 12,
		"H": 22, "I": 22, "J": 18, "K": 18, "L": 15, "M": 30, "N": 30,
	}
	for col, w := range widths {
		_ = f.SetColWidth(itemsSheet, col, col, w)
	}

	return nil
}

func writeSummarySection(f *excelize.File, sheet string, row int, title string, style int) error {
	startCell := fmt.Sprintf("A%d", row)
	endCell := fmt.Sprintf("B%d", row)
	if err := f.MergeCell(sheet, startCell, endCell); err != nil {
		return err
	}
	if err := f.SetCellStr(sheet, startCell, title); err != nil {
		return err
	}
	if err := f.SetCellStyle(sheet, startCell, endCell, style); err != nil {
		return err
	}
	return f.SetRowHeight(sheet, row, 22)
}

func writeSummaryTextRow(f *excelize.File, sheet string, row int, label, val string, s sheetStyles) error {
	aCell := fmt.Sprintf("A%d", row)
	bCell := fmt.Sprintf("B%d", row)
	if err := f.SetCellStr(sheet, aCell, label); err != nil {
		return err
	}
	if err := f.SetCellStr(sheet, bCell, val); err != nil {
		return err
	}
	_ = f.SetCellStyle(sheet, aCell, aCell, s.summaryLabel)
	_ = f.SetCellStyle(sheet, bCell, bCell, s.summaryText)
	return nil
}

func writeSummarySheet(f *excelize.File, loc *i18n.Localizer, itemsSheet, summarySheet string, doc QuoteDocument, s sheetStyles) error {
	// Row 1: Title banner
	if err := f.MergeCell(summarySheet, "A1", "B1"); err != nil {
		return err
	}
	if err := f.SetCellStr(summarySheet, "A1", loc.T("export_excel.summary_title")); err != nil {
		return err
	}
	if err := f.SetCellStyle(summarySheet, "A1", "B1", s.summaryTitle); err != nil {
		return err
	}
	_ = f.SetRowHeight(summarySheet, 1, 28)
	_ = f.SetRowHeight(summarySheet, 2, 8)

	// Row 3: Quote details section (kept neutral so rows 1-15 never trigger importer table detection)
	if err := writeSummarySection(f, summarySheet, 3, loc.T("export_excel.section_quote"), s.summarySection); err != nil {
		return err
	}

	var quoteName, quoteNumber, status, createdStr string
	version := 1
	if doc.Quote != nil {
		quoteName = doc.Quote.Name
		quoteNumber = doc.Quote.QuoteNumber
		status = doc.Quote.Status
		if doc.Quote.Version > 0 {
			version = doc.Quote.Version
		}
		if !doc.Quote.CreatedAt.IsZero() {
			createdStr = loc.DateTime(doc.Quote.CreatedAt)
		}
	}
	exportedAt := doc.ExportedAt
	if exportedAt.IsZero() {
		exportedAt = time.Now()
	}

	if err := writeSummaryTextRow(f, summarySheet, 4, loc.T("export_excel.field_quote_title"), quoteName, s); err != nil {
		return err
	}
	if err := writeSummaryTextRow(f, summarySheet, 5, loc.T("export_excel.field_quote_number"), quoteNumber, s); err != nil {
		return err
	}
	if err := writeSummaryTextRow(f, summarySheet, 6, loc.T("export_excel.field_version"), fmt.Sprintf("v%d", version), s); err != nil {
		return err
	}
	if err := writeSummaryTextRow(f, summarySheet, 7, loc.T("export_excel.field_status"), loc.StatusLabel(status), s); err != nil {
		return err
	}

	// Row 8: Fixed VAT rate cell referenced as $B$8 by Sheet 1 and financial formulas
	if err := f.SetCellStr(summarySheet, "A8", loc.T("export_excel.field_vat_rate")); err != nil {
		return err
	}
	if err := f.SetCellValue(summarySheet, "B8", round2(doc.VATRatePct)); err != nil {
		return err
	}
	_ = f.SetCellStyle(summarySheet, "A8", "A8", s.summaryLabel)
	_ = f.SetCellStyle(summarySheet, "B8", "B8", s.summaryVATRate)

	if err := writeSummaryTextRow(f, summarySheet, 9, loc.T("export_excel.field_created_at"), createdStr, s); err != nil {
		return err
	}
	if err := writeSummaryTextRow(f, summarySheet, 10, loc.T("export_excel.field_exported_at"), loc.DateTime(exportedAt), s); err != nil {
		return err
	}
	_ = f.SetRowHeight(summarySheet, 11, 8)

	// Row 12: Financial summary section
	if err := writeSummarySection(f, summarySheet, 12, loc.T("export_excel.section_financials"), s.summarySection); err != nil {
		return err
	}

	finLabels := []struct {
		row   int
		label string
	}{
		{13, loc.T("export_excel.field_item_count")},
		{14, loc.T("export_excel.field_base_net")},
		{15, loc.T("export_excel.field_total_markup")},
		{16, loc.T("export_excel.field_net_with_markup")},
		{17, loc.Tf("export_excel.field_vat_amount", loc.Percent(doc.VATRatePct))},
		{18, loc.T("export_excel.field_gross_total")},
	}
	for _, fl := range finLabels {
		aCell := fmt.Sprintf("A%d", fl.row)
		if err := f.SetCellStr(summarySheet, aCell, fl.label); err != nil {
			return err
		}
		if fl.row == 18 {
			_ = f.SetCellStyle(summarySheet, aCell, aCell, s.summaryGrossLbl)
		} else {
			_ = f.SetCellStyle(summarySheet, aCell, aCell, s.summaryLabel)
		}
	}

	if len(doc.Items) > 0 {
		itemsRef := quoteFormulaSheet(itemsSheet)
		lastRow := len(doc.Items) + 1
		formulas := []struct {
			cell    string
			formula string
			style   int
		}{
			{"B13", fmt.Sprintf("COUNTA(%s!B2:B%d)", itemsRef, lastRow), s.summaryInt},
			{"B14", fmt.Sprintf("ROUND(SUMPRODUCT(%s!D2:D%d,%s!F2:F%d),2)", itemsRef, lastRow, itemsRef, lastRow), s.summaryMoney},
			{"B15", "ROUND(B16-B14,2)", s.summaryMoney},
			{"B16", fmt.Sprintf("ROUND(SUM(%s!J2:J%d),2)", itemsRef, lastRow), s.summaryMoney},
			{"B17", "ROUND(B16*$B$8/100,2)", s.summaryMoney},
			{"B18", "ROUND(B16+B17,2)", s.summaryGrossVal},
		}
		for _, fm := range formulas {
			if err := f.SetCellFormula(summarySheet, fm.cell, fm.formula); err != nil {
				return err
			}
			_ = f.SetCellStyle(summarySheet, fm.cell, fm.cell, fm.style)
		}
	} else {
		_ = f.SetCellValue(summarySheet, "B13", 0)
		_ = f.SetCellStyle(summarySheet, "B13", "B13", s.summaryInt)
		for row := 14; row <= 18; row++ {
			cell := fmt.Sprintf("B%d", row)
			_ = f.SetCellValue(summarySheet, cell, 0.0)
			if row == 18 {
				_ = f.SetCellStyle(summarySheet, cell, cell, s.summaryGrossVal)
			} else {
				_ = f.SetCellStyle(summarySheet, cell, cell, s.summaryMoney)
			}
		}
	}
	_ = f.SetRowHeight(summarySheet, 18, 22)
	_ = f.SetRowHeight(summarySheet, 19, 8)

	// Row 20+: Client section
	row := 20
	if err := writeSummarySection(f, summarySheet, row, loc.T("export_excel.section_client"), s.summarySection); err != nil {
		return err
	}
	row++

	var clientCompany, clientVatID, clientContact, clientEmail, clientPhone, clientAddress string
	if doc.Quote != nil {
		clientCompany = strings.TrimSpace(doc.Quote.ClientCompanyName)
		clientVatID = strings.TrimSpace(doc.Quote.ClientVatID)
		clientContact = strings.TrimSpace(doc.Quote.ClientContactName)
		clientEmail = strings.TrimSpace(doc.Quote.ClientEmail)
		clientPhone = strings.TrimSpace(doc.Quote.ClientPhone)
		clientAddress = strings.TrimSpace(doc.Quote.ClientAddress)
	}
	if clientCompany == "" {
		clientCompany = loc.T("common.na")
	}

	clientRows := []struct {
		label string
		val   string
	}{
		{loc.T("export_excel.field_company"), clientCompany},
		{loc.T("export_excel.field_vat_id"), clientVatID},
		{loc.T("export_excel.field_contact"), clientContact},
		{loc.T("export_excel.field_email"), clientEmail},
		{loc.T("export_excel.field_phone"), clientPhone},
		{loc.T("export_excel.field_address"), clientAddress},
	}
	for _, cr := range clientRows {
		if cr.val == "" {
			continue
		}
		if err := writeSummaryTextRow(f, summarySheet, row, cr.label, cr.val, s); err != nil {
			return err
		}
		row++
	}

	// Seller section (only when at least one field is non-empty)
	sellerRows := []struct {
		label string
		val   string
	}{
		{loc.T("export_excel.field_company"), strings.TrimSpace(doc.Seller.Name)},
		{loc.T("export_excel.field_vat_id"), strings.TrimSpace(doc.Seller.VatID)},
		{loc.T("export_excel.field_email"), strings.TrimSpace(doc.Seller.Email)},
		{loc.T("export_excel.field_phone"), strings.TrimSpace(doc.Seller.Phone)},
		{loc.T("export_excel.field_address"), strings.TrimSpace(doc.Seller.Address)},
		{loc.T("export_excel.field_payment_details"), strings.TrimSpace(doc.Seller.PaymentDetails)},
		{loc.T("export_excel.field_footer"), strings.TrimSpace(doc.Seller.Footer)},
	}
	hasSeller := false
	for _, sr := range sellerRows {
		if sr.val != "" {
			hasSeller = true
			break
		}
	}
	if hasSeller {
		_ = f.SetRowHeight(summarySheet, row, 8)
		row++
		if err := writeSummarySection(f, summarySheet, row, loc.T("export_excel.section_seller"), s.summarySection); err != nil {
			return err
		}
		row++
		for _, sr := range sellerRows {
			if sr.val == "" {
				continue
			}
			if err := writeSummaryTextRow(f, summarySheet, row, sr.label, sr.val, s); err != nil {
				return err
			}
			row++
		}
	}

	_ = f.SetColWidth(summarySheet, "A", "A", 28)
	_ = f.SetColWidth(summarySheet, "B", "B", 52)
	return nil
}
