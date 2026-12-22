package pdf

import (
	"errors"
	"fmt"
	"time"

	"github.com/signintech/gopdf"
)

// Render generates a complete A4 PDF document from doc using pure Go and embedded Liberation Sans fonts.
func Render(doc Document) ([]byte, error) {
	if doc.Quote == nil {
		return nil, errors.New("pdf: quote is required")
	}

	layout, ok := ParseLayout(string(doc.Layout))
	if !ok {
		return nil, fmt.Errorf("pdf: unsupported layout %q", doc.Layout)
	}
	doc.Layout = layout

	loc := doc.localizer()
	doc.Localizer = loc

	var bottomReservedMM float64 = 20.0
	c, err := newCanvas(bottomReservedMM)
	if err != nil {
		return nil, err
	}

	createdAt := doc.IssueDate
	if createdAt.IsZero() {
		createdAt = doc.Quote.CreatedAt
	}
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	title := loc.Tf("print.title", doc.Quote.ID, doc.Quote.Name)
	author := firstNonEmpty(doc.Seller.Name, loc.T("app.name"))
	c.gp.SetInfo(gopdf.PdfInfo{
		Title:        title,
		Author:       author,
		Subject:      doc.Quote.QuoteNumber,
		Creator:      "quote-generator",
		Producer:     "quote-generator (signintech/gopdf)",
		CreationDate: createdAt,
	})

	switch layout {
	case LayoutClassic:
		err = renderClassic(c, doc)
	default:
		err = renderModern(c, doc)
	}
	if err != nil {
		return nil, fmt.Errorf("pdf: render %s layout: %w", layout, err)
	}

	data, err := c.gp.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("pdf: encode bytes: %w", err)
	}
	return data, nil
}
