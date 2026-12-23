package pdf

import (
	"fmt"
	"strings"

	"github.com/signintech/gopdf"
)

var (
	classicHeaderNavy    = rgb{16, 42, 67}    // #102a43
	classicTitleRed      = rgb{231, 76, 60}   // #e74c3c
	classicBlueAccent    = rgb{52, 152, 219}  // #3498db
	classicBillBg        = rgb{245, 246, 247} // #f5f6f7
	classicTableHeader   = rgb{52, 73, 94}    // #34495e
	classicRowAlt        = rgb{244, 246, 248} // #f4f6f8
	classicTotalsLabelBg = rgb{44, 62, 80}    // #2c3e50
	classicGrandBg       = rgb{46, 204, 113}  // #2ecc71
	classicBorderLight   = rgb{214, 214, 214} // #d6d6d6
	classicBorderDark    = rgb{51, 51, 51}    // #333333
	classicTextMuted     = rgb{85, 85, 85}    // #555555
)

func renderClassic(c *canvas, doc Document) error {
	loc := doc.localizer()

	sellerName := firstNonEmpty(doc.Seller.Name, loc.T("print.default_company_name"))
	sellerAddr := firstNonEmpty(doc.Seller.Address, loc.T("print.default_company_address"))
	sellerEmail := firstNonEmpty(doc.Seller.Email, loc.T("print.default_company_email"))
	clientName := firstNonEmpty(doc.Quote.ClientCompanyName, loc.T("print.default_client_name"))

	// Header: seller info left, bold red quote heading and meta right.
	const (
		leftW  = 112.0
		rightW = 70.0
	)
	rightX := pageMarginXMM + contentWidthMM - rightW
	startY := pageTopMM

	if err := c.setFont(true, 14.5); err != nil {
		return err
	}
	nameLines := c.wrapLines(sellerName, leftW)
	nameLH := lineHeightMM(14.5, 1.25)
	c.setTextColor(classicHeaderNavy)
	if err := c.drawLines(pageMarginXMM, startY, leftW, nameLH, nameLines, gopdf.Left|gopdf.Top); err != nil {
		return err
	}
	leftY := startY + float64(len(nameLines))*nameLH + 1.5

	if err := c.setFont(false, 8.8); err != nil {
		return err
	}
	infoLH := lineHeightMM(8.8, 1.38)
	c.setTextColor(colorBlack)
	for _, line := range []string{sellerAddr, sellerEmail} {
		wrapped := c.wrapLines(line, leftW)
		if err := c.drawLines(pageMarginXMM, leftY, leftW, infoLH, wrapped, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
		leftY += float64(len(wrapped)) * infoLH
	}
	if strings.TrimSpace(doc.Seller.Phone) != "" {
		wrapped := c.wrapLines(loc.T("print.phone_prefix")+" "+doc.Seller.Phone, leftW)
		if err := c.drawLines(pageMarginXMM, leftY, leftW, infoLH, wrapped, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
		leftY += float64(len(wrapped)) * infoLH
	}
	if strings.TrimSpace(doc.Seller.VatID) != "" {
		wrapped := c.wrapLines(loc.T("print.vat_id_prefix")+" "+doc.Seller.VatID, leftW)
		if err := c.drawLines(pageMarginXMM, leftY, leftW, infoLH, wrapped, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
		leftY += float64(len(wrapped)) * infoLH
	}

	// Right column.
	rightY := startY
	if err := c.setFont(true, 17); err != nil {
		return err
	}
	titleLH := lineHeightMM(17, 1.2)
	c.setTextColor(classicTitleRed)
	if err := c.drawText(rightX, rightY, rightW, titleLH, loc.T("print.heading_classic"), gopdf.Right|gopdf.Top); err != nil {
		return err
	}
	rightY += titleLH + 2.0

	drawKV := func(label, value string) error {
		line := label + " " + value
		c.setTextColor(colorBlack)
		if err := c.drawFittedText(rightX, rightY, rightW, infoLH, line, gopdf.Right|gopdf.Top, false, 8.8, 7.0); err != nil {
			return err
		}
		rightY += infoLH + 0.3
		return nil
	}
	quoteNum := doc.Quote.QuoteNumber
	if quoteNum == "" && doc.Quote.ID > 0 {
		quoteNum = fmt.Sprintf("#%d", doc.Quote.ID)
	}
	if err := drawKV(loc.T("print.number_label"), quoteNum); err != nil {
		return err
	}
	if !doc.IssueDate.IsZero() {
		if err := drawKV(loc.T("print.date_label"), loc.Date(doc.IssueDate)); err != nil {
			return err
		}
	}
	if !doc.ValidUntil.IsZero() {
		if err := drawKV(loc.T("print.valid_until_label"), loc.Date(doc.ValidUntil)); err != nil {
			return err
		}
	}

	headerBottom := maxFloat(leftY, rightY) + 4.5
	c.drawLine(pageMarginXMM, headerBottom, pageMarginXMM+contentWidthMM, headerBottom, classicBorderDark, 0.6)
	c.y = headerBottom + 5.5

	// Bill-to callout box with blue left accent bar.
	const (
		billPadX = 4.5
		billPadY = 3.5
		accentW  = 1.4
	)
	billTextW := contentWidthMM - accentW - 2*billPadX
	if err := c.setFont(true, 9.5); err != nil {
		return err
	}
	billHeadLH := lineHeightMM(9.5, 1.3)
	clientLines := c.wrapLines(clientName, billTextW)
	clientLH := lineHeightMM(9.5, 1.35)

	var detailWrapped []string
	detailLH := lineHeightMM(8.6, 1.36)
	if details := clientDetailLines(doc); len(details) > 0 {
		if err := c.setFont(false, 8.6); err != nil {
			return err
		}
		for _, dl := range details {
			detailWrapped = append(detailWrapped, c.wrapLines(dl, billTextW)...)
		}
	}

	billH := 2*billPadY + billHeadLH + 1.2 + float64(len(clientLines))*clientLH
	if len(detailWrapped) > 0 {
		billH += 0.8 + float64(len(detailWrapped))*detailLH
	}

	c.fillRect(pageMarginXMM, c.y, contentWidthMM, billH, classicBillBg)
	c.fillRect(pageMarginXMM, c.y, accentW, billH, classicBlueAccent)

	by := c.y + billPadY
	if err := c.setFont(true, 9.2); err != nil {
		return err
	}
	c.setTextColor(classicHeaderNavy)
	if err := c.drawText(pageMarginXMM+accentW+billPadX, by, billTextW, billHeadLH, loc.T("print.bill_to_classic"), gopdf.Left|gopdf.Top); err != nil {
		return err
	}
	by += billHeadLH + 1.2
	if err := c.setFont(true, 9.5); err != nil {
		return err
	}
	c.setTextColor(colorBlack)
	if err := c.drawLines(pageMarginXMM+accentW+billPadX, by, billTextW, clientLH, clientLines, gopdf.Left|gopdf.Top); err != nil {
		return err
	}
	by += float64(len(clientLines)) * clientLH
	if len(detailWrapped) > 0 {
		by += 0.8
		if err := c.setFont(false, 8.6); err != nil {
			return err
		}
		c.setTextColor(classicTextMuted)
		if err := c.drawLines(pageMarginXMM+accentW+billPadX, by, billTextW, detailLH, detailWrapped, gopdf.Left|gopdf.Top); err != nil {
			return err
		}
	}
	c.y += billH + 6.0

	if len(doc.Items) == 0 {
		if err := renderEmptyState(c, loc.T("print.no_items"), classicTextMuted, classicBorderLight); err != nil {
			return err
		}
	} else {
		st := tableStyle{
			headerBg:        &classicTableHeader,
			headerText:      colorWhite,
			headerBorderCol: classicTableHeader,
			headerBorderW:   0.2,
			headerFontSize:  7.0,
			headerUppercase: true,
			headerPadY:      2.5,
			headerLineH:     lineHeightMM(7.0, 1.3),
			bodyText:        colorBlack,
			bodyFontSize:    7.8,
			bodyMinFontSize: 6.2,
			bodyLineH:       lineHeightMM(7.8, 1.36),
			bodyPadY:        2.5,
			descText:        classicTextMuted,
			descFontSize:    6.9,
			descLineH:       lineHeightMM(6.9, 1.36),
			descGapY:        1.0,
			rowAltBg:        classicRowAlt,
			rowDividerCol:   classicBorderLight,
			rowDividerW:     0.2,
			cellPadX:        1.5,
			posHeaderKey:    "print.col_pos_classic",
			nameHeaderKey:   "print.col_name_classic",
			colNameBold:     false,
		}
		if err := renderItemsTable(c, doc, st); err != nil {
			return err
		}

		c.y += 6.0
		if err := renderClassicTotals(c, doc); err != nil {
			return err
		}

		if err := renderClassicTerms(c, doc); err != nil {
			return err
		}
	}

	// Running page counter footer on every page.
	return c.renderFooters(func(pageNum, totalPages int) error {
		const ruleY = 281.0
		const textY = 283.5
		c.drawLine(pageMarginXMM, ruleY, pageMarginXMM+contentWidthMM, ruleY, classicBorderLight, 0.25)
		if err := c.setFont(false, 7.2); err != nil {
			return err
		}
		c.setTextColor(classicTextMuted)
		return c.drawText(pageMarginXMM, textY, contentWidthMM, lineHeightMM(7.2, 1.3), pageCounterText(doc, pageNum, totalPages), gopdf.Center|gopdf.Top)
	})
}

func renderClassicTotals(c *canvas, doc Document) error {
	loc := doc.localizer()
	const (
		totalsW = 86.0
		labelW  = 49.0
		valW    = totalsW - labelW
		rowH    = 7.8
		grandH  = 9.0
		totalH  = 2*rowH + grandH
	)
	if err := c.ensureSpace(totalH); err != nil {
		return err
	}
	tx := pageMarginXMM + contentWidthMM - totalsW
	y := c.y

	drawStdRow := func(label, value string) error {
		c.fillRect(tx, y, labelW, rowH, classicTotalsLabelBg)
		c.fillRect(tx+labelW, y, valW, rowH, colorWhite)
		c.drawLine(tx, y+rowH, tx+totalsW, y+rowH, classicBorderLight, 0.2)
		if err := c.setFont(true, 8.2); err != nil {
			return err
		}
		c.setTextColor(colorWhite)
		if err := c.drawText(tx+2.5, y, labelW-5.0, rowH, label, gopdf.Left|gopdf.Middle); err != nil {
			return err
		}
		c.setTextColor(colorBlack)
		if err := c.drawFittedText(tx+labelW+2.0, y, valW-4.5, rowH, value, gopdf.Right|gopdf.Middle, false, 8.2, 6.5); err != nil {
			return err
		}
		y += rowH
		return nil
	}

	if err := drawStdRow(loc.T("print.total_net_classic"), loc.Money(doc.Totals.SumTotalValueWithMarkup)); err != nil {
		return err
	}
	if err := drawStdRow(loc.Tf("print.total_vat_classic", loc.Percent(doc.VATRatePct)), loc.Money(doc.Totals.SumVAT)); err != nil {
		return err
	}

	// Grand total row: green background with dark bold text matching @media print.
	c.fillRect(tx, y, totalsW, grandH, classicGrandBg)
	if err := c.setFont(true, 9.0); err != nil {
		return err
	}
	c.setTextColor(colorBlack)
	if err := c.drawText(tx+2.5, y, labelW-5.0, grandH, loc.T("print.total_gross_classic"), gopdf.Left|gopdf.Middle); err != nil {
		return err
	}
	if err := c.drawFittedText(tx+labelW+2.0, y, valW-4.5, grandH, loc.Money(doc.Totals.SumTotalValueWithVAT), gopdf.Right|gopdf.Middle, true, 9.2, 7.0); err != nil {
		return err
	}
	c.y = y + grandH
	return nil
}

func renderClassicTerms(c *canvas, doc Document) error {
	loc := doc.localizer()
	hasFooter := strings.TrimSpace(doc.Seller.Footer) != ""
	hasPayment := strings.TrimSpace(doc.Seller.PaymentDetails) != ""
	if !hasFooter && !hasPayment {
		return nil
	}

	c.y += 8.0
	if err := c.ensureSpace(12.0); err != nil {
		return err
	}
	c.drawLine(pageMarginXMM, c.y, pageMarginXMM+contentWidthMM, c.y, classicBorderLight, 0.3)
	c.y += 4.0

	lh := lineHeightMM(8.0, 1.42)
	if hasFooter {
		if err := c.setFont(false, 8.0); err != nil {
			return err
		}
		c.setTextColor(colorBlack)
		lines := c.wrapLines(doc.Seller.Footer, contentWidthMM)
		for _, line := range lines {
			if err := c.ensureSpace(lh); err != nil {
				return err
			}
			if line != "" {
				if err := c.drawText(pageMarginXMM, c.y, contentWidthMM, lh, line, gopdf.Center|gopdf.Top); err != nil {
					return err
				}
			}
			c.y += lh
		}
	}

	if hasPayment {
		if hasFooter {
			c.y += 3.0
		}
		if err := c.setFont(false, 7.8); err != nil {
			return err
		}
		c.setTextColor(classicTextMuted)
		paymentText := loc.T("print.payment_details_classic") + " " + doc.Seller.PaymentDetails
		lines := c.wrapLines(paymentText, contentWidthMM)
		payLH := lineHeightMM(7.8, 1.4)
		for _, line := range lines {
			if err := c.ensureSpace(payLH); err != nil {
				return err
			}
			if line != "" {
				if err := c.drawText(pageMarginXMM, c.y, contentWidthMM, payLH, line, gopdf.Center|gopdf.Top); err != nil {
					return err
				}
			}
			c.y += payLH
		}
	}
	return nil
}
