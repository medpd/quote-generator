package server

import (
	"bytes"
	"context"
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

func appCSSHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(web.AppCSS)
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

func parseAndCalculateNetValue(r *http.Request, vatRate float64) (float64, error) {
	return parseAndCalculateNetValueForLocale(r, vatRate, i18n.Default().Localizer(i18n.DefaultLang, nil))
}

func parseAndCalculateNetValueForLocale(r *http.Request, vatRate float64, loc *i18n.Localizer) (float64, error) {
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

func parseMarkupValue(r *http.Request) (float64, error) {
	return parseMarkupValueForLocale(r, i18n.Default().Localizer(i18n.DefaultLang, nil))
}

func parseMarkupValueForLocale(r *http.Request, loc *i18n.Localizer) (float64, error) {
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
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(web.FaviconSVG)
}

func (app *Application) healthHandler(w http.ResponseWriter, r *http.Request) {
	if err := app.store.Ping(r.Context()); err != nil {
		app.logger.ErrorContext(r.Context(), "Health check failed", slog.Any("error", err))
		http.Error(w, `{"status":"error"}`, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, `{"status":"ok"}`)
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

func validatePassword(password string) string {
	return validatePasswordForLocale(password, i18n.Default().Localizer(i18n.DefaultLang, nil))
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
