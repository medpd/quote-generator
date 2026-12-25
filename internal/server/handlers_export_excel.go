package server

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/medpd/quote-generator/internal/exporter"
)

func buildExportExcelURL(quoteID int, requestedVersion int, lang string) string {
	params := url.Values{}
	params.Set("id", strconv.Itoa(quoteID))
	if requestedVersion > 0 {
		params.Set("version", strconv.Itoa(requestedVersion))
	}
	if lang = strings.TrimSpace(lang); lang != "" {
		params.Set("lang", lang)
	}
	return "/export-quote-excel?" + params.Encode()
}

func (app *Application) exportQuoteExcelHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, app.localizer(r).T("error.method_not_allowed"), http.StatusMethodNotAllowed)
		return
	}

	ctx := r.Context()
	user := currentUser(r)
	q := r.URL.Query()
	uiLoc := app.localizer(r)

	loaded, errStatus, errMsg := app.loadQuoteForExport(ctx, user.ID, q.Get("id"), q.Get("version"))
	if errStatus != 0 {
		http.Error(w, errMsg, errStatus)
		return
	}

	loc := uiLoc
	if langParam := strings.TrimSpace(q.Get("lang")); langParam != "" {
		if !app.bundle().IsSupported(langParam) {
			http.Error(w, "Invalid language", http.StatusBadRequest)
			return
		}
		loc = app.bundle().Localizer(langParam, app.loc)
	}

	var requestedVersion int
	if rawVer := strings.TrimSpace(q.Get("version")); rawVer != "" {
		if ver, err := strconv.Atoi(rawVer); err == nil && ver > 0 {
			requestedVersion = ver
		}
	}

	doc := exporter.QuoteDocument{
		Localizer:        loc,
		Quote:            loaded.Quote,
		RequestedVersion: requestedVersion,
		Items:            loaded.Items,
		Totals:           loaded.Totals,
		VATRatePct:       loaded.Quote.VATRate,
		Seller: exporter.SellerInfo{
			Name:           loaded.Settings["your_company_name"],
			Address:        loaded.Settings["your_company_address"],
			Email:          loaded.Settings["your_company_email"],
			Phone:          loaded.Settings["your_company_phone"],
			VatID:          loaded.Settings["your_company_vat_id"],
			Footer:         loaded.Settings["quote_footer"],
			PaymentDetails: loaded.Settings["quote_payment_details"],
		},
		ExportedAt: time.Now().In(app.loc),
	}

	xlsxBytes, err := exporter.RenderQuoteExcel(doc)
	if err != nil {
		app.logger.ErrorContext(ctx, "Failed to render quote Excel", slog.Int("quoteID", loaded.Quote.ID), slog.Int("version", requestedVersion), slog.Any("error", err))
		http.Error(w, loc.T("export_excel.error_failed"), http.StatusInternalServerError)
		return
	}

	filename := exporter.BuildFilename(doc)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", exporter.ContentDisposition(filename))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(xlsxBytes)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := w.Write(xlsxBytes); err != nil {
		app.logger.ErrorContext(ctx, "Failed to write Excel response", slog.Int("quoteID", loaded.Quote.ID), slog.Any("error", err))
	}
}
