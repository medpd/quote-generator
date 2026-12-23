package server

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/medpd/quote-generator/internal/pdf"
)

func (app *Application) exportQuotePDFHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, app.localizer(r).T("error.method_not_allowed"), http.StatusMethodNotAllowed)
		return
	}

	ctx := r.Context()
	user := currentUser(r)
	q := r.URL.Query()

	loc := app.localizer(r)
	if langParam := strings.TrimSpace(q.Get("lang")); langParam != "" {
		if !app.bundle().IsSupported(langParam) {
			http.Error(w, "Invalid language", http.StatusBadRequest)
			return
		}
		loc = app.bundle().Localizer(langParam, app.loc)
	}

	disposition := "attachment"
	if dispRaw := strings.ToLower(strings.TrimSpace(q.Get("disposition"))); dispRaw != "" {
		if dispRaw != "attachment" && dispRaw != "inline" {
			http.Error(w, "Invalid disposition", http.StatusBadRequest)
			return
		}
		disposition = dispRaw
	}

	cols, err := pdf.ParseHiddenColumns(q.Get("hide"))
	if err != nil {
		http.Error(w, "Invalid hide parameter", http.StatusBadRequest)
		return
	}

	loaded, errStatus, errMsg := app.loadQuoteForExport(ctx, user.ID, q.Get("id"), q.Get("version"))
	if errStatus != 0 {
		http.Error(w, errMsg, errStatus)
		return
	}

	var layout pdf.Layout
	if rawLayout := strings.TrimSpace(q.Get("layout")); rawLayout != "" {
		parsed, ok := pdf.ParseLayout(rawLayout)
		if !ok {
			http.Error(w, "Invalid layout", http.StatusBadRequest)
			return
		}
		layout = parsed
	} else {
		rawDefault := loaded.Settings["default_pdf_layout"]
		if loaded.Quote.UserID != user.ID {
			if viewerLayout, err := app.store.GetSetting(ctx, "default_pdf_layout", user.ID); err == nil && viewerLayout != "" {
				rawDefault = viewerLayout
			}
		}
		parsed, ok := pdf.ParseLayout(rawDefault)
		if !ok {
			parsed = pdf.LayoutModern
		}
		layout = parsed
	}

	issueDate := time.Now().In(app.loc)
	if rawIssue := strings.TrimSpace(q.Get("issue_date")); rawIssue != "" {
		parsed, parseErr := time.ParseInLocation("2006-01-02", rawIssue, app.loc)
		if parseErr != nil {
			http.Error(w, "Invalid issue_date", http.StatusBadRequest)
			return
		}
		issueDate = parsed
	}

	validUntil := loaded.DefaultValidUntil
	if rawValid := strings.TrimSpace(q.Get("valid_until")); rawValid != "" {
		parsed, parseErr := time.ParseInLocation("2006-01-02", rawValid, app.loc)
		if parseErr != nil {
			http.Error(w, "Invalid valid_until", http.StatusBadRequest)
			return
		}
		validUntil = parsed
	}

	pdfDoc := pdf.Document{
		Layout:     layout,
		Localizer:  loc,
		Quote:      loaded.Quote,
		Items:      loaded.Items,
		Totals:     loaded.Totals,
		VATRatePct: loaded.Quote.VATRate,
		Seller: pdf.SellerInfo{
			Name:           loaded.Settings["your_company_name"],
			Address:        loaded.Settings["your_company_address"],
			Email:          loaded.Settings["your_company_email"],
			Phone:          loaded.Settings["your_company_phone"],
			VatID:          loaded.Settings["your_company_vat_id"],
			Footer:         loaded.Settings["quote_footer"],
			PaymentDetails: loaded.Settings["quote_payment_details"],
		},
		IssueDate:  issueDate,
		ValidUntil: validUntil,
		Columns:    cols,
	}

	pdfBytes, err := pdf.Render(pdfDoc)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to render quote PDF", slog.Int("quoteID", loaded.Quote.ID), slog.String("layout", string(layout)), slog.Any("error", err))
		http.Error(w, "Failed to generate PDF", http.StatusInternalServerError)
		return
	}

	filename := pdf.BuildFilename(pdfDoc)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", pdf.ContentDisposition(disposition, filename))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(pdfBytes)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := w.Write(pdfBytes); err != nil {
		app.logger.ErrorContext(ctx, "Failed to write PDF response", slog.Int("quoteID", loaded.Quote.ID), slog.Any("error", err))
	}
}
