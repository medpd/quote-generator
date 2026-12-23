package pdf

import (
	"strings"

	"github.com/signintech/gopdf"
)

type tableStyle struct {
	headerBg         *rgb
	headerText       rgb
	headerBorderCol  rgb
	headerBorderW    float64
	headerFontSize   float64
	headerUppercase  bool
	headerPadY       float64
	headerLineH      float64
	bodyText         rgb
	bodyFontSize     float64
	bodyMinFontSize  float64
	bodyLineH        float64
	bodyPadY         float64
	descText         rgb
	descFontSize     float64
	descLineH        float64
	descGapY         float64
	rowAltBg         rgb
	rowDividerCol    rgb
	rowDividerW      float64
	cellPadX         float64
	posHeaderKey     string
	nameHeaderKey    string
	colNameBold      bool
	colWarrantyLabel string
}

type tableColumn struct {
	label   string
	width   float64
	align   int
	kind    string
	wrap    bool
	numeric bool
}

func buildTableColumns(doc Document, st tableStyle) []tableColumn {
	loc := doc.localizer()
	cols := doc.Columns

	// Base widths sum to 186mm when all 8 columns are visible.
	const (
		posW      = 7.5
		nameBaseW = 53.5
		warrantyW = 20.0
		qtyW      = 11.0
		unitNetW  = 23.5
		unitGrsW  = 23.5
		lineNetW  = 23.5
		lineGrsW  = 23.5
	)

	nameW := nameBaseW
	if cols.HideWarranty {
		nameW += warrantyW
	}
	if cols.HideUnitNet {
		nameW += unitNetW
	}
	if cols.HideUnitGross {
		nameW += unitGrsW
	}
	if cols.HideLineNet {
		nameW += lineNetW
	}
	if cols.HideLineGross {
		nameW += lineGrsW
	}

	headerLabel := func(text string) string {
		if st.headerUppercase {
			return strings.ToUpper(text)
		}
		return text
	}

	result := []tableColumn{
		{label: headerLabel(loc.T(st.posHeaderKey)), width: posW, align: gopdf.Center | gopdf.Middle, kind: "pos"},
		{label: headerLabel(loc.T(st.nameHeaderKey)), width: nameW, align: gopdf.Left | gopdf.Top, kind: "name", wrap: true},
	}
	if !cols.HideWarranty {
		label := st.colWarrantyLabel
		if label == "" {
			label = loc.T("print.col_warranty")
		}
		result = append(result, tableColumn{label: headerLabel(label), width: warrantyW, align: gopdf.Center | gopdf.Top, kind: "warranty", wrap: true})
	}
	result = append(result, tableColumn{label: headerLabel(loc.T("print.col_qty")), width: qtyW, align: gopdf.Center | gopdf.Top, kind: "qty", numeric: true})
	if !cols.HideUnitNet {
		result = append(result, tableColumn{label: headerLabel(loc.T("print.col_unit_net")), width: unitNetW, align: gopdf.Right | gopdf.Top, kind: "unit_net", numeric: true})
	}
	if !cols.HideUnitGross {
		result = append(result, tableColumn{label: headerLabel(loc.T("print.col_unit_gross")), width: unitGrsW, align: gopdf.Right | gopdf.Top, kind: "unit_gross", numeric: true})
	}
	if !cols.HideLineNet {
		result = append(result, tableColumn{label: headerLabel(loc.T("print.col_line_net")), width: lineNetW, align: gopdf.Right | gopdf.Top, kind: "line_net", numeric: true})
	}
	if !cols.HideLineGross {
		result = append(result, tableColumn{label: headerLabel(loc.T("print.col_line_gross")), width: lineGrsW, align: gopdf.Right | gopdf.Top, kind: "line_gross", numeric: true})
	}
	return result
}

func measureTableHeader(c *canvas, cols []tableColumn, st tableStyle) (float64, [][]string, error) {
	if err := c.setFont(true, st.headerFontSize); err != nil {
		return 0, nil, err
	}
	wrapped := make([][]string, len(cols))
	maxLines := 1
	for i, col := range cols {
		lines := c.wrapLines(col.label, col.width-2*st.cellPadX)
		if len(lines) == 0 {
			lines = []string{""}
		}
		wrapped[i] = lines
		if len(lines) > maxLines {
			maxLines = len(lines)
		}
	}
	h := float64(maxLines)*st.headerLineH + 2*st.headerPadY
	return h, wrapped, nil
}

func drawTableHeader(c *canvas, cols []tableColumn, wrapped [][]string, headerH float64, st tableStyle) error {
	y := c.y
	if st.headerBg != nil {
		c.fillRect(pageMarginXMM, y, contentWidthMM, headerH, *st.headerBg)
	}
	if err := c.setFont(true, st.headerFontSize); err != nil {
		return err
	}
	c.setTextColor(st.headerText)

	x := pageMarginXMM
	for i, col := range cols {
		lines := wrapped[i]
		textBlockH := float64(len(lines)) * st.headerLineH
		startY := y + (headerH-textBlockH)/2
		hAlign := gopdf.Left
		if col.align&gopdf.Center != 0 {
			hAlign = gopdf.Center
		} else if col.align&gopdf.Right != 0 {
			hAlign = gopdf.Right
		}
		if err := c.drawLines(x+st.cellPadX, startY, col.width-2*st.cellPadX, st.headerLineH, lines, hAlign|gopdf.Middle); err != nil {
			return err
		}
		x += col.width
	}

	if st.headerBorderW > 0 {
		c.drawLine(pageMarginXMM, y+headerH, pageMarginXMM+contentWidthMM, y+headerH, st.headerBorderCol, st.headerBorderW)
	}
	c.y = y + headerH
	return nil
}

type measuredRow struct {
	height    float64
	cells     [][]string
	raw       []string
	nameH     float64
	descLines []string
}

func measureTableRow(c *canvas, doc Document, idx int, cols []tableColumn, st tableStyle) (measuredRow, error) {
	loc := doc.localizer()
	item := doc.Items[idx]

	raw := make([]string, len(cols))
	cells := make([][]string, len(cols))
	maxCellH := st.bodyLineH
	var nameH float64
	var descLines []string

	for i, col := range cols {
		var val string
		switch col.kind {
		case "pos":
			val = loc.Int(idx + 1)
		case "name":
			val = item.Name
		case "warranty":
			val = item.Gwarancja
		case "qty":
			val = loc.Int(item.Quantity)
		case "unit_net":
			val = loc.Money(item.UnitValueWithMarkup())
		case "unit_gross":
			val = loc.Money(item.UnitValueWithVAT())
		case "line_net":
			val = loc.Money(item.LineTotalValueWithMarkup())
		case "line_gross":
			val = loc.Money(item.LineTotalValueWithVAT())
		}
		raw[i] = val

		if col.wrap {
			bold := col.kind == "name" && st.colNameBold
			if err := c.setFont(bold, st.bodyFontSize); err != nil {
				return measuredRow{}, err
			}
			innerW := col.width - 2*st.cellPadX
			lines := c.wrapLines(val, innerW)
			if len(lines) == 0 {
				lines = []string{""}
			}
			cells[i] = lines
			cellH := float64(len(lines)) * st.bodyLineH
			if col.kind == "name" {
				nameH = cellH
				if desc := strings.TrimSpace(item.Description); desc != "" && st.descFontSize > 0 && st.descLineH > 0 {
					if err := c.setFont(false, st.descFontSize); err != nil {
						return measuredRow{}, err
					}
					descLines = c.wrapLines(desc, innerW)
					if len(descLines) > 0 {
						cellH = nameH + st.descGapY + float64(len(descLines))*st.descLineH
					}
				}
			}
			if cellH > maxCellH {
				maxCellH = cellH
			}
		} else {
			cells[i] = []string{val}
		}
	}

	return measuredRow{
		height:    maxCellH + 2*st.bodyPadY,
		cells:     cells,
		raw:       raw,
		nameH:     nameH,
		descLines: descLines,
	}, nil
}

func renderItemsTable(c *canvas, doc Document, st tableStyle) error {
	// Promote item names to bold whenever at least one item includes a description,
	// establishing clear visual hierarchy across all rows.
	for _, item := range doc.Items {
		if strings.TrimSpace(item.Description) != "" {
			st.colNameBold = true
			break
		}
	}

	cols := buildTableColumns(doc, st)
	headerH, wrappedHeader, err := measureTableHeader(c, cols, st)
	if err != nil {
		return err
	}

	if len(doc.Items) == 0 {
		return nil
	}

	rows := make([]measuredRow, len(doc.Items))
	for i := range doc.Items {
		mr, err := measureTableRow(c, doc, i, cols, st)
		if err != nil {
			return err
		}
		rows[i] = mr
	}

	// Prevent orphan header: ensure header + first row fit together before starting the table.
	if err := c.ensureSpace(headerH + rows[0].height); err != nil {
		return err
	}

	if err := drawTableHeader(c, cols, wrappedHeader, headerH, st); err != nil {
		return err
	}

	prevHook := c.onNewPage
	c.onNewPage = func() error {
		return drawTableHeader(c, cols, wrappedHeader, headerH, st)
	}
	defer func() { c.onNewPage = prevHook }()

	for i, mr := range rows {
		if c.y+mr.height > c.pageBottomLimit && c.y > c.pageTop {
			if err := c.newPage(); err != nil {
				return err
			}
		}

		rowY := c.y
		if (i+1)%2 == 0 {
			c.fillRect(pageMarginXMM, rowY, contentWidthMM, mr.height, st.rowAltBg)
		}

		c.setTextColor(st.bodyText)
		x := pageMarginXMM
		for colIdx, col := range cols {
			innerX := x + st.cellPadX
			innerW := col.width - 2*st.cellPadX
			textY := rowY + st.bodyPadY

			hAlign := gopdf.Left
			if col.align&gopdf.Center != 0 {
				hAlign = gopdf.Center
			} else if col.align&gopdf.Right != 0 {
				hAlign = gopdf.Right
			}

			if col.wrap {
				bold := col.kind == "name" && st.colNameBold
				if err := c.setFont(bold, st.bodyFontSize); err != nil {
					return err
				}
				if err := c.drawLines(innerX, textY, innerW, st.bodyLineH, mr.cells[colIdx], hAlign|gopdf.Top); err != nil {
					return err
				}
				if col.kind == "name" && len(mr.descLines) > 0 {
					if err := c.setFont(false, st.descFontSize); err != nil {
						return err
					}
					c.setTextColor(st.descText)
					descY := textY + mr.nameH + st.descGapY
					if err := c.drawLines(innerX, descY, innerW, st.descLineH, mr.descLines, gopdf.Left|gopdf.Top); err != nil {
						return err
					}
					c.setTextColor(st.bodyText)
				}
			} else if col.numeric {
				if err := c.drawFittedText(innerX, textY, innerW, st.bodyLineH, mr.raw[colIdx], hAlign|gopdf.Top, false, st.bodyFontSize, st.bodyMinFontSize); err != nil {
					return err
				}
			} else {
				if err := c.setFont(false, st.bodyFontSize); err != nil {
					return err
				}
				if err := c.drawText(innerX, textY, innerW, st.bodyLineH, mr.raw[colIdx], hAlign|gopdf.Top); err != nil {
					return err
				}
			}
			x += col.width
		}

		c.drawLine(pageMarginXMM, rowY+mr.height, pageMarginXMM+contentWidthMM, rowY+mr.height, st.rowDividerCol, st.rowDividerW)
		c.y = rowY + mr.height
	}

	return nil
}
