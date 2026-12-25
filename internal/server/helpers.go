package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/web"
)

func ifNoneMatchMatches(header, etag string) bool {
	if header == "" {
		return false
	}
	target := strings.TrimPrefix(etag, "W/")
	for _, part := range strings.Split(header, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "*" {
			return true
		}
		if strings.TrimPrefix(candidate, "W/") == target {
			return true
		}
	}
	return false
}

func serveEmbeddedAsset(w http.ResponseWriter, r *http.Request, contentType string, data []byte, hash, etag string) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("ETag", etag)
	if r.URL.Query().Get("v") == hash {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "public, max-age=0, must-revalidate")
	}
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func appCSSHandler(w http.ResponseWriter, r *http.Request) {
	serveEmbeddedAsset(w, r, "text/css; charset=utf-8", web.AppCSS, web.AppCSSHash(), web.AppCSSETag())
}

func (app *Application) fetchAndPrepareDisplayData(ctx context.Context, userID int, vatRatePct float64) ([]model.DisplayRecord, float64, float64, float64, float64, error) {
	dbRecords, err := app.store.GetAll(ctx, userID)
	if err != nil {
		return nil, 0, 0, 0, 0, fmt.Errorf("failed to get all records: %w", err)
	}

	displayRecords, totals := model.DBRecordsToDisplayRecords(ctx, app.logger, dbRecords, vatRatePct)

	return displayRecords, totals.SumTotalValue, totals.SumTotalMarkup, totals.SumTotalValueWithMarkup, totals.SumTotalValueWithVAT, nil
}

func (app *Application) userDefaultVATRate(ctx context.Context, userID int) float64 {
	raw, err := app.store.GetSetting(ctx, "default_vat_rate", userID)
	if err != nil || raw == "" {
		return model.DefaultVATRate
	}
	rate, err := model.ParseVATRate(raw)
	if err != nil {
		return model.DefaultVATRate
	}
	return rate
}

func (app *Application) activeDraftVATRate(ctx context.Context, userID int) float64 {
	if dm, err := app.store.GetDraftMeta(ctx, userID); err == nil && dm != nil && dm.VATRate != nil {
		if *dm.VATRate >= 0 && *dm.VATRate <= 100 {
			return *dm.VATRate
		}
	}
	return app.userDefaultVATRate(ctx, userID)
}

func localizeVATError(loc *i18n.Localizer, err error) string {
	switch {
	case errors.Is(err, model.ErrVATRateEmpty):
		return loc.T("error.vat_empty")
	case errors.Is(err, model.ErrVATRateInvalid):
		return loc.T("error.vat_invalid")
	case errors.Is(err, model.ErrVATRateOutOfRange):
		return loc.T("error.vat_range")
	default:
		return err.Error()
	}
}

func parseAndCalculateNetValue(r *http.Request, vatRate float64, loc *i18n.Localizer) (float64, error) {
	valueNetRaw := model.TrimPriceSpaces(r.FormValue("value_net"))
	valueGrossRaw := model.TrimPriceSpaces(r.FormValue("value_gross"))
	valueSource := strings.TrimSpace(r.FormValue("value_source"))
	var valueFloat float64
	var err error

	parseGross := func() (float64, error) {
		valueGrossFloat, parseErr := model.ParsePrice(valueGrossRaw)
		if parseErr != nil {
			return 0, fmt.Errorf("%s", loc.T("error.gross_invalid"))
		}
		if valueGrossFloat <= 0 {
			return 0, fmt.Errorf("%s", loc.T("error.gross_positive"))
		}
		return valueGrossFloat / (1 + vatRate), nil
	}

	if valueSource == "gross" && valueGrossRaw != "" {
		valueFloat, err = parseGross()
		if err != nil {
			return 0, err
		}
	} else if valueNetRaw != "" {
		valueFloat, err = model.ParsePrice(valueNetRaw)
		if err != nil {
			return 0, fmt.Errorf("%s", loc.T("error.net_invalid"))
		}
	} else if valueGrossRaw != "" {
		valueFloat, err = parseGross()
		if err != nil {
			return 0, err
		}
	} else {
		return 0, fmt.Errorf("%s", loc.T("error.value_required"))
	}

	if valueFloat <= 0 || math.Round(valueFloat*100) < 1 {
		return 0, fmt.Errorf("%s", loc.T("error.value_min"))
	}

	return valueFloat, nil
}

func parseMarkupValue(r *http.Request, loc *i18n.Localizer) (float64, error) {
	markupStr := strings.TrimSpace(r.FormValue("markup"))
	if markupStr == "" {
		return 0.0, nil
	}
	markupStr = strings.ReplaceAll(markupStr, ",", ".")

	markupFloat, err := strconv.ParseFloat(markupStr, 64)
	if err != nil || math.IsNaN(markupFloat) || math.IsInf(markupFloat, 0) {
		return 0, fmt.Errorf("%s", loc.T("error.markup_invalid"))
	}
	if markupFloat < 0 {
		return 0, fmt.Errorf("%s", loc.T("error.markup_negative"))
	}
	return markupFloat, nil
}

func faviconHandler(w http.ResponseWriter, r *http.Request) {
	serveEmbeddedAsset(w, r, "image/svg+xml; charset=utf-8", web.FaviconSVG, web.FaviconHash(), web.FaviconETag())
}

func (app *Application) healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := app.store.Ping(r.Context()); err != nil {
		app.logger.ErrorContext(r.Context(), "Health check failed", slog.Any("error", err))
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(struct {
			Status string `json:"status"`
		}{Status: "error"})
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}{
		Status:  "ok",
		Version: app.versionString(),
	})
}

func (app *Application) render(
	w http.ResponseWriter,
	r *http.Request,
	templateName string,
	data any,
) {
	var buf bytes.Buffer
	if err := app.templates.ExecuteTemplate(&buf, templateName, data); err != nil {
		app.logger.ErrorContext(
			r.Context(),
			"Error executing template",
			slog.String("template", templateName),
			slog.Any("error", err),
		)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := buf.WriteTo(w); err != nil {
		app.logger.ErrorContext(
			r.Context(),
			"Error writing rendered template",
			slog.String("template", templateName),
			slog.Any("error", err),
		)
	}
}

func redirectFlash(w http.ResponseWriter, r *http.Request, param string, path string, msg string) {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	http.Redirect(
		w,
		r,
		path+sep+param+"="+template.URLQueryEscaper(msg),
		http.StatusSeeOther,
	)
}

func sanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

func validatePasswordForLocale(password string, loc *i18n.Localizer) string {
	if len(password) < 8 {
		return loc.T("auth.error_password_too_short")
	}
	if len(password) > 72 {
		return loc.T("auth.error_password_too_long")
	}
	return ""
}

func parseFormID(r *http.Request, key string) (int, error) {
	id, err := strconv.Atoi(r.FormValue(key))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid %s", key)
	}

	return id, nil
}

func requirePost(w http.ResponseWriter, r *http.Request, redirectTo string) bool {
	if r.Method == http.MethodPost {
		return true
	}

	http.Redirect(w, r, redirectTo, http.StatusSeeOther)
	return false
}
