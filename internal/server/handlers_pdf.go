package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/internal/pdf"
)

type pdfQueryOptions struct {
	Layout     pdf.Layout
	Localizer  *i18n.Localizer
	IssueDate  time.Time
	ValidUntil time.Time
	Columns    pdf.ColumnVisibility
}

type pdfQueryDefaults struct {
	Layout     pdf.Layout
	Lang       string
	IssueDate  time.Time
	ValidUntil time.Time
}

func (app *Application) resolveDefaultPDFLayout(ctx context.Context, userID int, loaded *loadedQuoteDoc) pdf.Layout {
	rawDefault := loaded.Settings["default_pdf_layout"]
	if loaded.Quote.UserID != userID {
		if viewerLayout, err := app.store.GetSetting(ctx, "default_pdf_layout", userID); err == nil && viewerLayout != "" {
			rawDefault = viewerLayout
		}
	}
	parsed, ok := pdf.ParseLayout(rawDefault)
	if !ok {
		parsed = pdf.LayoutModern
	}
	return parsed
}

func (app *Application) parsePDFQueryOptions(r *http.Request, user *model.User, loaded *loadedQuoteDoc) (pdfQueryOptions, pdfQueryDefaults, string) {
	ctx := r.Context()
	q := r.URL.Query()
	uiLoc := app.localizer(r)

	defaults := pdfQueryDefaults{
		Layout:     app.resolveDefaultPDFLayout(ctx, user.ID, loaded),
		Lang:       uiLoc.Lang(),
		IssueDate:  time.Now().In(app.loc),
		ValidUntil: loaded.DefaultValidUntil,
	}

	loc := uiLoc
	if langParam := strings.TrimSpace(q.Get("lang")); langParam != "" {
		if !app.bundle().IsSupported(langParam) {
			return pdfQueryOptions{}, defaults, "Invalid language"
		}
		loc = app.bundle().Localizer(langParam, app.loc)
	}

	cols, err := pdf.ParseHiddenColumns(q.Get("hide"))
	if err != nil {
		return pdfQueryOptions{}, defaults, "Invalid hide parameter"
	}

	layout := defaults.Layout
	if rawLayout := strings.TrimSpace(q.Get("layout")); rawLayout != "" {
		parsed, ok := pdf.ParseLayout(rawLayout)
		if !ok {
			return pdfQueryOptions{}, defaults, "Invalid layout"
		}
		layout = parsed
	}

	issueDate := defaults.IssueDate
	if rawIssue := strings.TrimSpace(q.Get("issue_date")); rawIssue != "" {
		parsed, parseErr := time.ParseInLocation("2006-01-02", rawIssue, app.loc)
		if parseErr != nil {
			return pdfQueryOptions{}, defaults, "Invalid issue_date"
		}
		issueDate = parsed
	}

	validUntil := defaults.ValidUntil
	if rawValid := strings.TrimSpace(q.Get("valid_until")); rawValid != "" {
		parsed, parseErr := time.ParseInLocation("2006-01-02", rawValid, app.loc)
		if parseErr != nil {
			return pdfQueryOptions{}, defaults, "Invalid valid_until"
		}
		validUntil = parsed
	}

	return pdfQueryOptions{
		Layout:     layout,
		Localizer:  loc,
		IssueDate:  issueDate,
		ValidUntil: validUntil,
		Columns:    cols,
	}, defaults, ""
}

func buildExportPDFURL(quoteID int, requestedVersion int, opts pdfQueryOptions, disposition string) string {
	params := url.Values{}
	params.Set("id", strconv.Itoa(quoteID))
	if requestedVersion > 0 {
		params.Set("version", strconv.Itoa(requestedVersion))
	}
	params.Set("layout", string(opts.Layout))
	params.Set("lang", opts.Localizer.Lang())
	params.Set("issue_date", opts.IssueDate.Format("2006-01-02"))
	params.Set("valid_until", opts.ValidUntil.Format("2006-01-02"))
	if hidden := opts.Columns.HiddenKeys(); hidden != "" {
		params.Set("hide", hidden)
	}
	if disposition != "" {
		params.Set("disposition", disposition)
	}
	return "/export-quote-pdf?" + params.Encode()
}

func (app *Application) pdfPreviewHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, app.localizer(r).T("error.method_not_allowed"), http.StatusMethodNotAllowed)
		return
	}

	ctx := r.Context()
	user := currentUser(r)
	uiLoc := app.localizer(r)
	q := r.URL.Query()

	loaded, errStatus, errMsg := app.loadQuoteForExport(ctx, user.ID, q.Get("id"), q.Get("version"))
	if errStatus != 0 {
		http.Error(w, errMsg, errStatus)
		return
	}

	var requestedVersion int
	if rawVer := strings.TrimSpace(q.Get("version")); rawVer != "" {
		if ver, err := strconv.Atoi(rawVer); err == nil && ver > 0 {
			requestedVersion = ver
		}
	}

	opts, defaults, parseErr := app.parsePDFQueryOptions(r, user, loaded)
	if parseErr != "" {
		http.Error(w, parseErr, http.StatusBadRequest)
		return
	}

	isOwner := loaded.Quote.UserID == user.ID
	var ownerEmail string
	if !isOwner {
		if owner, err := app.store.GetUserByID(ctx, loaded.Quote.UserID); err == nil && owner != nil {
			ownerEmail = owner.Email
		}
	}

	backURL := "/quotes"
	backLabel := uiLoc.T("versions.back")
	if requestedVersion > 0 {
		backURL = fmt.Sprintf("/quote-versions?id=%d", loaded.Quote.ID)
		backLabel = uiLoc.T("pdf_preview.back_versions")
	} else if !isOwner {
		backURL = "/quotes?scope=shared"
		backLabel = uiLoc.T("versions.back_shared")
	}

	data := QuotePDFPreviewData{
		BasePageData:      app.basePageData(r, uiLoc, user),
		Quote:             loaded.Quote,
		RequestedVersion:  requestedVersion,
		ItemCount:         len(loaded.Items),
		IsOwner:           isOwner,
		OwnerEmail:        ownerEmail,
		BackURL:           backURL,
		BackLabel:         backLabel,
		Layout:            string(opts.Layout),
		DefaultLayout:     string(defaults.Layout),
		PDFLang:           opts.Localizer.Lang(),
		DefaultPDFLang:    defaults.Lang,
		IssueDate:         opts.IssueDate.Format("2006-01-02"),
		DefaultIssueDate:  defaults.IssueDate.Format("2006-01-02"),
		ValidUntil:        opts.ValidUntil.Format("2006-01-02"),
		DefaultValidUntil: defaults.ValidUntil.Format("2006-01-02"),
		HideUnitNet:       opts.Columns.HideUnitNet,
		HideUnitGross:     opts.Columns.HideUnitGross,
		HideLineNet:       opts.Columns.HideLineNet,
		HideLineGross:     opts.Columns.HideLineGross,
		HideWarranty:      opts.Columns.HideWarranty,
		HideSubject:       opts.Columns.HideSubject,
		PreviewPDFURL:     buildExportPDFURL(loaded.Quote.ID, requestedVersion, opts, "inline"),
		DownloadPDFURL:    buildExportPDFURL(loaded.Quote.ID, requestedVersion, opts, "attachment"),
		DownloadExcelURL:  buildExportExcelURL(loaded.Quote.ID, requestedVersion, opts.Localizer.Lang()),
	}

	app.render(w, r, "quote_pdf_preview.html", data)
}

func (app *Application) exportQuotePDFHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, app.localizer(r).T("error.method_not_allowed"), http.StatusMethodNotAllowed)
		return
	}

	ctx := r.Context()
	user := currentUser(r)
	q := r.URL.Query()

	disposition := "attachment"
	if dispRaw := strings.ToLower(strings.TrimSpace(q.Get("disposition"))); dispRaw != "" {
		if dispRaw != "attachment" && dispRaw != "inline" {
			http.Error(w, "Invalid disposition", http.StatusBadRequest)
			return
		}
		disposition = dispRaw
	}

	loaded, errStatus, errMsg := app.loadQuoteForExport(ctx, user.ID, q.Get("id"), q.Get("version"))
	if errStatus != 0 {
		http.Error(w, errMsg, errStatus)
		return
	}

	opts, _, parseErr := app.parsePDFQueryOptions(r, user, loaded)
	if parseErr != "" {
		http.Error(w, parseErr, http.StatusBadRequest)
		return
	}

	pdfDoc := pdf.Document{
		Layout:     opts.Layout,
		Localizer:  opts.Localizer,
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
		IssueDate:  opts.IssueDate,
		ValidUntil: opts.ValidUntil,
		Columns:    opts.Columns,
	}

	pdfBytes, err := pdf.Render(pdfDoc)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to render quote PDF", slog.Int("quoteID", loaded.Quote.ID), slog.String("layout", string(opts.Layout)), slog.Any("error", err))
		http.Error(w, "Failed to generate PDF", http.StatusInternalServerError)
		return
	}

	filename := pdf.BuildFilename(pdfDoc)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", pdf.ContentDisposition(disposition, filename))
	w.Header().Set("Cache-Control", "private, no-store")
	if disposition == "inline" {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(pdfBytes)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := w.Write(pdfBytes); err != nil {
		app.logger.ErrorContext(ctx, "Failed to write PDF response", slog.Int("quoteID", loaded.Quote.ID), slog.Any("error", err))
	}
}
