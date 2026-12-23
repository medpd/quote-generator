package pdf

import (
	"fmt"
	"strings"

	"github.com/signintech/gopdf"
)

var (
	modernInkPrimary   = rgb{15, 23, 42}    // #0f172a
	modernInkSecondary = rgb{71, 85, 105}   // #475569
	modernInkMuted     = rgb{100, 116, 139} // #64748b
	modernAccent       = rgb{30, 58, 95}    // #1e3a5f
	modernAccentSoft   = rgb{241, 245, 249} // #f1f5f9
	modernAccentBorder = rgb{203, 213, 225} // #cbd5e1
	modernLineSubtle   = rgb{226, 232, 240} // #e2e8f0
	modernRowAlt       = rgb{248, 250, 252} // #f8fafc
	modernGrandBg      = rgb{15, 23, 42}    // #0f172a
)

func renderModern(c *canvas, doc Document) error {
	loc := doc.localizer()

	sellerName := firstNonEmpty(doc.Seller.Name, loc.T("print.default_company_name"))
	sellerAddr := firstNonEmpty(doc.Seller.Address, loc.T("print.default_company_address"))
	sellerEmail := firstNonEmpty(doc.Seller.Email, loc.T("print.default_company_email"))
	clientName := firstNonEmpty(doc.Quote.ClientCompanyName, loc.T("print.default_client_name"))

	// Top navy accent bar.
	c.fillRect(pageMarginXMM, pageTopMM, contentWidthMM, 1.2, modernAccent)
	c.y = pageTopMM + 5.2

	// Header: seller info left, quote metadata right.
	const (
		leftHeaderW  = 108.0
		rightHeaderW = 74.0
		headerGap    = contentWidthMM - leftHeaderW - rightHeaderW
	)
	rightX := pageMarginXMM + leftHeaderW + headerGap
	startY := c.y

	// Left: Seller block.
	if err := c.setFont(true, 14.5); err != nil {
		return err
	}
	sellerNameLines := c.wrapLines(sellerName, leftHeaderW)
	nameLineH := lineHeightMM(14.5, 1.25)
	c.setTextColor(modernInkPrimary)
	if err := c.drawLines(pageMarginXMM, startY, leftHeaderW, nameLineH, sellerNameLines, gopdf.Left|gopdf.Top); err != nil {
		return err
	}
	leftY := startY + float64(len(sellerNameLines))*nameLineH + 1.5

	if err := c.setFont(false, 8.5); err != nil {
		return err
	}
	metaLineH := lineHeightMM(8.5, 1.38)
	c.setTextColor(modernInkSecondary)

	addrLines := c.wrapLines(sellerAddr, leftHeaderW)
	if err := c.drawLines(pageMarginXMM, leftY, leftHeaderW, metaLineH, addrLines, gopdf.Left|gopdf.Top); err != nil {
		return err
	}
	leftY += float64(len(addrLines)) * metaLineH

	contactLine := sellerEmail
	if strings.TrimSpace(doc.Seller.Phone) != "" {
		contactLine += " · " + loc.T("print.phone_prefix") + " " + doc.Seller.Phone
	}
	contactLines := c.wrapLines(contactLine, leftHeaderW)
	if err := c.drawLines(pageMarginXMM, leftY, leftHeaderW, metaLineH, contactLines, gopdf.Left|gopdf.Top); err != nil {
		return err
	}
	leftY += float64(len(contactLines)) * metaLineH

	if strings.TrimSpace(doc.Seller.VatID) != "" {
		vatLine := loc.T("print.vat_id_prefix") + " " + doc.Seller.VatID
		vatLines := c.wrapLines(vatLine, leftHeaderW)
		if err := c.drawLines(pageMarginXMM, leftY, leftHeaderW, metaLineH, vatLines, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
		leftY += float64(len(vatLines)) * metaLineH
	}

	// Right: Quote kicker, number, dates.
	rightY := startY
	if err := c.setFont(true, 7.5); err != nil {
		return err
	}
	kickerH := lineHeightMM(7.5, 1.3)
	c.setTextColor(modernAccent)
	if err := c.drawText(rightX, rightY, rightHeaderW, kickerH, strings.ToUpper(loc.T("print.heading_modern")), gopdf.Right|gopdf.Top); err != nil {
		return err
	}
	rightY += kickerH + 1.0

	quoteNum := doc.Quote.QuoteNumber
	if quoteNum == "" && doc.Quote.ID > 0 {
		quoteNum = fmt.Sprintf("#%d", doc.Quote.ID)
	}
	numH := lineHeightMM(13, 1.25)
	c.setTextColor(modernInkPrimary)
	if err := c.drawFittedText(rightX, rightY, rightHeaderW, numH, quoteNum, gopdf.Right|gopdf.Top, true, 13, 9.5); err != nil {
		return err
	}
	rightY += numH + 2.2

	const (
		dateLabelW = 50.0
		dateValW   = 21.0
		dateGap    = rightHeaderW - dateLabelW - dateValW
	)
	dateRowH := lineHeightMM(8.5, 1.38)
	drawDateRow := func(label, value string) error {
		if err := c.setFont(false, 8.5); err != nil {
			return err
		}
		c.setTextColor(modernInkMuted)
		if err := c.drawText(rightX, rightY, dateLabelW, dateRowH, label, gopdf.Right|gopdf.Top); err != nil {
			return err
		}
		if err := c.setFont(true, 8.5); err != nil {
			return err
		}
		c.setTextColor(modernInkPrimary)
		if err := c.drawText(rightX+dateLabelW+dateGap, rightY, dateValW, dateRowH, value, gopdf.Right|gopdf.Top); err != nil {
			return err
		}
		rightY += dateRowH + 0.6
		return nil
	}
	if !doc.IssueDate.IsZero() {
		if err := drawDateRow(loc.T("print.issue_date_label"), loc.Date(doc.IssueDate)); err != nil {
			return err
		}
	}
	if !doc.ValidUntil.IsZero() {
		if err := drawDateRow(loc.T("print.valid_until_label"), loc.Date(doc.ValidUntil)); err != nil {
			return err
		}
	}

	headerBottom := maxFloat(leftY, rightY) + 4.5
	c.drawLine(pageMarginXMM, headerBottom, pageMarginXMM+contentWidthMM, headerBottom, modernLineSubtle, 0.3)
	c.y = headerBottom + 5.5

	// Executive Summary Band: Client card left + KPI gross highlight card right.
	const (
		clientCardW = 106.0
		cardGap     = 5.0
		kpiCardW    = contentWidthMM - clientCardW - cardGap
		cardPadX    = 4.5
		cardPadY    = 4.0
	)
	kpiX := pageMarginXMM + clientCardW + cardGap

	if err := c.setFont(true, 7); err != nil {
		return err
	}
	eyebrowH := lineHeightMM(7, 1.3)

	if err := c.setFont(true, 10.5); err != nil {
		return err
	}
	clientTextW := clientCardW - 2*cardPadX
	clientNameLines := c.wrapLines(clientName, clientTextW)
	clientNameH := lineHeightMM(10.5, 1.28)

	var detailWrapped []string
	detailLineH := lineHeightMM(8.0, 1.36)
	if details := clientDetailLines(doc); len(details) > 0 {
		if err := c.setFont(false, 8.0); err != nil {
			return err
		}
		for _, dl := range details {
			detailWrapped = append(detailWrapped, c.wrapLines(dl, clientTextW)...)
		}
	}

	var subjectLines []string
	subjectLineH := lineHeightMM(8.2, 1.38)
	if !doc.Columns.HideSubject && strings.TrimSpace(doc.Quote.Name) != "" {
		if err := c.setFont(false, 8.2); err != nil {
			return err
		}
		subjectLines = c.wrapLines(loc.T("print.subject_prefix")+" "+doc.Quote.Name, clientTextW)
	}

	leftCardH := 2*cardPadY + eyebrowH + 1.5 + float64(len(clientNameLines))*clientNameH
	if len(detailWrapped) > 0 {
		leftCardH += 0.8 + float64(len(detailWrapped))*detailLineH
	}
	if len(subjectLines) > 0 {
		leftCardH += 1.0 + float64(len(subjectLines))*subjectLineH
	}

	kpiAmtH := lineHeightMM(15, 1.2)
	kpiSubH := lineHeightMM(7.8, 1.35)
	rightCardH := 2*cardPadY + eyebrowH + 1.8 + kpiAmtH + 1.2 + kpiSubH
	bandH := maxFloat(leftCardH, rightCardH)

	// Draw Client Card.
	if err := c.drawBox(pageMarginXMM, c.y, clientCardW, bandH, 1.5, &colorWhite, &modernLineSubtle, 0.25); err != nil {
		return err
	}
	cy := c.y + cardPadY
	if err := c.setFont(true, 6.8); err != nil {
		return err
	}
	c.setTextColor(modernInkMuted)
	if err := c.drawText(pageMarginXMM+cardPadX, cy, clientTextW, eyebrowH, strings.ToUpper(loc.T("print.bill_to_modern")), gopdf.Left|gopdf.Top); err != nil {
		return err
	}
	cy += eyebrowH + 1.5
	if err := c.setFont(true, 10.5); err != nil {
		return err
	}
	c.setTextColor(modernInkPrimary)
	if err := c.drawLines(pageMarginXMM+cardPadX, cy, clientTextW, clientNameH, clientNameLines, gopdf.Left|gopdf.Top); err != nil {
		return err
	}
	cy += float64(len(clientNameLines)) * clientNameH
	if len(detailWrapped) > 0 {
		cy += 0.8
		if err := c.setFont(false, 8.0); err != nil {
			return err
		}
		c.setTextColor(modernInkSecondary)
		if err := c.drawLines(pageMarginXMM+cardPadX, cy, clientTextW, detailLineH, detailWrapped, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
		cy += float64(len(detailWrapped)) * detailLineH
	}
	cy += 1.0
	if len(subjectLines) > 0 {
		if err := c.setFont(false, 8.2); err != nil {
			return err
		}
		c.setTextColor(modernInkSecondary)
		if err := c.drawLines(pageMarginXMM+cardPadX, cy, clientTextW, subjectLineH, subjectLines, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
	}

	// Draw KPI Card (vertically centered content inside bandH).
	if err := c.drawBox(kpiX, c.y, kpiCardW, bandH, 1.5, &modernAccentSoft, &modernAccentBorder, 0.25); err != nil {
		return err
	}
	kpiInnerH := eyebrowH + 1.8 + kpiAmtH + 1.2 + kpiSubH
	ky := c.y + (bandH-kpiInnerH)/2
	if err := c.setFont(true, 6.8); err != nil {
		return err
	}
	c.setTextColor(modernInkMuted)
	if err := c.drawText(kpiX+cardPadX, ky, kpiCardW-2*cardPadX, eyebrowH, strings.ToUpper(loc.T("print.kpi_gross_label")), gopdf.Right|gopdf.Top); err != nil {
		return err
	}
	ky += eyebrowH + 1.8
	c.setTextColor(modernInkPrimary)
	if err := c.drawFittedText(kpiX+cardPadX, ky, kpiCardW-2*cardPadX, kpiAmtH, loc.Money(doc.Totals.SumTotalValueWithVAT), gopdf.Right|gopdf.Top, true, 15, 10); err != nil {
		return err
	}
	ky += kpiAmtH + 1.2
	kpiSub := loc.Tf("print.kpi_sub", loc.Money(doc.Totals.SumTotalValueWithMarkup), loc.Percent(doc.VATRatePct))
	c.setTextColor(modernInkMuted)
	if err := c.drawFittedText(kpiX+cardPadX, ky, kpiCardW-2*cardPadX, kpiSubH, kpiSub, gopdf.Right|gopdf.Top, false, 7.8, 6.2); err != nil {
		return err
	}

	c.y += bandH + 6.5

	// Empty state or Swiss-grid items table.
	if len(doc.Items) == 0 {
		if err := renderEmptyState(c, loc.T("print.no_items"), modernInkMuted, modernLineSubtle); err != nil {
			return err
		}
	} else {
		st := tableStyle{
			headerBg:        nil,
			headerText:      modernInkMuted,
			headerBorderCol: modernInkPrimary,
			headerBorderW:   0.6,
			headerFontSize:  6.8,
			headerUppercase: true,
			headerPadY:      2.2,
			headerLineH:     lineHeightMM(6.8, 1.3),
			bodyText:        modernInkPrimary,
			bodyFontSize:    7.8,
			bodyMinFontSize: 6.2,
			bodyLineH:       lineHeightMM(7.8, 1.38),
			bodyPadY:        2.5,
			descText:        modernInkSecondary,
			descFontSize:    6.9,
			descLineH:       lineHeightMM(6.9, 1.36),
			descGapY:        1.0,
			rowAltBg:        modernRowAlt,
			rowDividerCol:   modernLineSubtle,
			rowDividerW:     0.2,
			cellPadX:        1.5,
			posHeaderKey:    "print.col_pos_modern",
			nameHeaderKey:   "print.col_name_modern",
			colNameBold:     false,
		}
		if err := renderItemsTable(c, doc, st); err != nil {
			return err
		}
		c.y += 6.0

		if err := renderModernBottomGrid(c, doc); err != nil {
			return err
		}
	}

	// Running footer on every page.
	footerLeft := sellerName
	if strings.TrimSpace(doc.Quote.QuoteNumber) != "" {
		footerLeft += " · " + loc.Tf("print.footer_quote_number", doc.Quote.QuoteNumber)
	}
	return c.renderFooters(func(pageNum, totalPages int) error {
		const ruleY = 281.0
		const textY = 283.5
		c.drawLine(pageMarginXMM, ruleY, pageMarginXMM+contentWidthMM, ruleY, modernLineSubtle, 0.25)
		if err := c.setFont(false, 7.2); err != nil {
			return err
		}
		c.setTextColor(modernInkMuted)
		lh := lineHeightMM(7.2, 1.3)
		if err := c.drawText(pageMarginXMM, textY, contentWidthMM-40, lh, footerLeft, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
		counter := pageCounterText(doc, pageNum, totalPages)
		return c.drawText(pageMarginXMM+contentWidthMM-40, textY, 40, lh, counter, gopdf.Right|gopdf.Top)
	})
}

func renderModernBottomGrid(c *canvas, doc Document) error {
	loc := doc.localizer()
	const (
		termsW   = 104.0
		gridGap  = 7.0
		totalsW  = contentWidthMM - termsW - gridGap // 75mm
		headingH = 3.5
		textLH   = 3.9 // ~7.8pt * 1.4
		rowH     = 7.4
		grandH   = 9.2
		totalsH  = 2*rowH + grandH // 24mm
	)
	totalsX := pageMarginXMM + termsW + gridGap

	type termBlock struct {
		title string
		raw   string
		lines []string
	}
	var blocks []termBlock
	if err := c.setFont(false, 7.8); err != nil {
		return err
	}
	if strings.TrimSpace(doc.Seller.PaymentDetails) != "" {
		blocks = append(blocks, termBlock{
			title: strings.ToUpper(loc.T("print.payment_terms_modern")),
			raw:   doc.Seller.PaymentDetails,
			lines: c.wrapLines(doc.Seller.PaymentDetails, termsW),
		})
	}
	if strings.TrimSpace(doc.Seller.Footer) != "" {
		blocks = append(blocks, termBlock{
			title: strings.ToUpper(loc.T("print.notes_modern")),
			raw:   doc.Seller.Footer,
			lines: c.wrapLines(doc.Seller.Footer, termsW),
		})
	}

	leftH := 0.0
	for i, b := range blocks {
		if i > 0 {
			leftH += 4.0
		}
		leftH += headingH + 1.0 + float64(len(b.lines))*textLH
	}

	drawTotalsCard := func(y float64) error {
		// Base white rounded fill.
		if err := c.drawBox(totalsX, y, totalsW, totalsH, 1.5, &colorWhite, nil, 0); err != nil {
			return err
		}
		// Net row.
		ry := y
		if err := c.setFont(false, 8.2); err != nil {
			return err
		}
		c.setTextColor(modernInkSecondary)
		if err := c.drawText(totalsX+4.0, ry, 34.0, rowH, loc.T("print.total_net_modern"), gopdf.Left|gopdf.Middle); err != nil {
			return err
		}
		c.setTextColor(modernInkPrimary)
		if err := c.drawFittedText(totalsX+38.0, ry, totalsW-42.0, rowH, loc.Money(doc.Totals.SumTotalValueWithMarkup), gopdf.Right|gopdf.Middle, true, 8.2, 6.5); err != nil {
			return err
		}
		c.drawLine(totalsX, ry+rowH, totalsX+totalsW, ry+rowH, modernLineSubtle, 0.2)

		// VAT row.
		ry += rowH
		if err := c.setFont(false, 8.2); err != nil {
			return err
		}
		c.setTextColor(modernInkSecondary)
		if err := c.drawText(totalsX+4.0, ry, 34.0, rowH, loc.Tf("print.total_vat_modern", loc.Percent(doc.VATRatePct)), gopdf.Left|gopdf.Middle); err != nil {
			return err
		}
		c.setTextColor(modernInkPrimary)
		if err := c.drawFittedText(totalsX+38.0, ry, totalsW-42.0, rowH, loc.Money(doc.Totals.SumVAT), gopdf.Right|gopdf.Middle, true, 8.2, 6.5); err != nil {
			return err
		}

		// Grand total dark bottom-rounded bar.
		ry += rowH
		if err := c.fillBottomRoundedRect(totalsX, ry, totalsW, grandH, 1.5, modernGrandBg); err != nil {
			return err
		}
		if err := c.setFont(true, 9.2); err != nil {
			return err
		}
		c.setTextColor(colorWhite)
		if err := c.drawText(totalsX+4.0, ry, 32.0, grandH, loc.T("print.total_gross_modern"), gopdf.Left|gopdf.Middle); err != nil {
			return err
		}
		if err := c.drawFittedText(totalsX+36.0, ry, totalsW-40.0, grandH, loc.Money(doc.Totals.SumTotalValueWithVAT), gopdf.Right|gopdf.Middle, true, 9.5, 7.0); err != nil {
			return err
		}
		// Crisp rounded border drawn on top of fills so corners match seamlessly.
		return c.drawBox(totalsX, y, totalsW, totalsH, 1.5, nil, &modernLineSubtle, 0.25)
	}

	pageMaxH := c.pageBottomLimit - c.pageTop
	blockH := maxFloat(leftH, totalsH)

	// Keep the entire bottom grid together whenever it fits on a single page.
	if blockH <= pageMaxH {
		if err := c.ensureSpace(blockH); err != nil {
			return err
		}
		startY := c.y
		if err := drawTotalsCard(startY); err != nil {
			return err
		}
		ty := startY
		for i, b := range blocks {
			if i > 0 {
				ty += 4.0
			}
			if err := c.setFont(true, 6.8); err != nil {
				return err
			}
			c.setTextColor(modernInkMuted)
			if err := c.drawText(pageMarginXMM, ty, termsW, headingH, b.title, gopdf.Left|gopdf.Top); err != nil {
				return err
			}
			ty += headingH + 1.0
			if err := c.setFont(false, 7.8); err != nil {
				return err
			}
			c.setTextColor(modernInkSecondary)
			if err := c.drawLines(pageMarginXMM, ty, termsW, textLH, b.lines, gopdf.Left|gopdf.Top); err != nil {
				return err
			}
			ty += float64(len(b.lines)) * textLH
		}
		c.y = startY + blockH
		return nil
	}

	// Extraordinarily long payment/notes text: keep totals box intact, then paginate terms cleanly.
	if err := c.ensureSpace(totalsH); err != nil {
		return err
	}
	if err := drawTotalsCard(c.y); err != nil {
		return err
	}
	c.y += totalsH + 5.0
	for i, b := range blocks {
		if i > 0 {
			c.y += 4.0
		}
		if err := c.ensureSpace(headingH + 1.0 + textLH); err != nil {
			return err
		}
		if err := c.setFont(true, 6.8); err != nil {
			return err
		}
		c.setTextColor(modernInkMuted)
		if err := c.drawText(pageMarginXMM, c.y, contentWidthMM, headingH, b.title, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
		c.y += headingH + 1.0
		if err := c.setFont(false, 7.8); err != nil {
			return err
		}
		c.setTextColor(modernInkSecondary)
		// Re-wrap across full contentWidthMM for readability below the totals card.
		lines := c.wrapLines(b.raw, contentWidthMM)
		for _, line := range lines {
			if err := c.ensureSpace(textLH); err != nil {
				return err
			}
			if line != "" {
				if err := c.drawText(pageMarginXMM, c.y, contentWidthMM, textLH, line, gopdf.Left|gopdf.Top); err != nil {
					return err
				}
			}
			c.y += textLH
		}
	}
	return nil
}

func renderEmptyState(c *canvas, msg string, textCol, borderCol rgb) error {
	const boxH = 22.0
	if err := c.drawBox(pageMarginXMM, c.y, contentWidthMM, boxH, 1.5, &colorWhite, &borderCol, 0.25); err != nil {
		return err
	}
	if err := c.setFont(true, 10); err != nil {
		return err
	}
	c.setTextColor(textCol)
	if err := c.drawText(pageMarginXMM+4, c.y, contentWidthMM-8, boxH, msg, gopdf.Center|gopdf.Middle); err != nil {
		return err
	}
	c.y += boxH + 6.0
	return nil
}

func clientDetailLines(doc Document) []string {
	if doc.Quote == nil {
		return nil
	}
	loc := doc.localizer()
	var lines []string
	if addr := strings.TrimSpace(doc.Quote.ClientAddress); addr != "" {
		addr = strings.ReplaceAll(addr, "\r\n", "\n")
		for _, part := range strings.Split(addr, "\n") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
	}
	if vatID := strings.TrimSpace(doc.Quote.ClientVatID); vatID != "" {
		lines = append(lines, loc.T("print.vat_id_prefix")+" "+vatID)
	}
	if contact := strings.TrimSpace(doc.Quote.ClientContactName); contact != "" {
		lines = append(lines, loc.T("print.contact_prefix")+" "+contact)
	}
	var contactParts []string
	if email := strings.TrimSpace(doc.Quote.ClientEmail); email != "" {
		contactParts = append(contactParts, email)
	}
	if phone := strings.TrimSpace(doc.Quote.ClientPhone); phone != "" {
		contactParts = append(contactParts, loc.T("print.phone_prefix")+" "+phone)
	}
	if len(contactParts) > 0 {
		lines = append(lines, strings.Join(contactParts, " · "))
	}
	return lines
}

func firstNonEmpty(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
