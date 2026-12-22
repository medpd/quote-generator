package server

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"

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

func parseAndCalculateNetValue(r *http.Request, vatRate float64) (float64, error) {
	valueNetRaw := model.TrimPriceSpaces(r.FormValue("value_net"))
	valueGrossRaw := model.TrimPriceSpaces(r.FormValue("value_gross"))
	valueSource := strings.TrimSpace(r.FormValue("value_source"))
	var valueFloat float64
	var err error

	parseGross := func() (float64, error) {
		valueGrossFloat, parseErr := model.ParsePrice(valueGrossRaw)
		if parseErr != nil {
			return 0, fmt.Errorf("nieprawidłowa wartość brutto: wprowadź liczbę")
		}
		if valueGrossFloat <= 0 {
			return 0, fmt.Errorf("wartość brutto musi być liczbą dodatnią")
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
			return 0, fmt.Errorf("nieprawidłowa wartość netto: wprowadź liczbę")
		}
	} else if valueGrossRaw != "" {
		valueFloat, err = parseGross()
		if err != nil {
			return 0, err
		}
	} else {
		return 0, fmt.Errorf("wprowadź wartość netto lub brutto")
	}

	if valueFloat <= 0 || math.Round(valueFloat*100) < 1 {
		return 0, fmt.Errorf("wartość musi wynosić co najmniej 0.01")
	}

	return valueFloat, nil
}

func parseMarkupValue(r *http.Request) (float64, error) {
	markupStr := r.FormValue("markup")
	if markupStr == "" {
		return 0.0, nil
	}

	markupFloat, err := strconv.ParseFloat(markupStr, 64)
	if err != nil {
		return 0, fmt.Errorf("nieprawidłowa wartość marży: wprowadź liczbę")
	}
	if markupFloat < 0 {
		return 0, fmt.Errorf("marża nie może być ujemna")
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
	if len(password) < 8 {
		return "Hasło musi mieć co najmniej 8 znaków"
	}
	if len(password) > 72 {
		return "Hasło może mieć maksymalnie 72 bajty"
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
