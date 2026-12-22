package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/binary"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gorilla/sessions"
)

//go:embed static/app.css
var appCSS []byte

//go:embed static/favicon.svg
var appFaviconSVG []byte

func appCSSHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(appCSS)
}

func dbRecordsToDisplayRecords(
	ctx context.Context,
	logger *slog.Logger,
	dbRecords []DBRecord,
	vatRatePct float64,
) ([]DisplayRecord, Totals) {
	var records []DisplayRecord
	var sumTotalValueG, sumTotalValueWithMarkupG int64

	for _, dbRec := range dbRecords {
		valueFloat, err := strconv.ParseFloat(dbRec.Value, 64)
		if err != nil {
			logger.WarnContext(
				ctx,
				"Error parsing stored value, using 0.0",
				slog.Int("recordID", dbRec.ID),
				slog.String("rawValue", dbRec.Value),
				slog.Any("error", err),
			)
			valueFloat = 0
		}

		markupFloat, err := strconv.ParseFloat(dbRec.Markup, 64)
		if err != nil {
			logger.WarnContext(
				ctx,
				"Error parsing stored markup, using 0.0",
				slog.Int("recordID", dbRec.ID),
				slog.String("rawMarkup", dbRec.Markup),
				slog.Any("error", err),
			)
			markupFloat = 0
		}

		rec := DisplayRecord{
			ID:        dbRec.ID,
			Name:      dbRec.Name,
			Value:     valueFloat,
			Quantity:  dbRec.Quantity,
			Markup:    markupFloat,
			VATRate:   vatRatePct,
			Comments:  dbRec.Comments,
			Gwarancja: dbRec.Gwarancja,
		}

		records = append(records, rec)

		sumTotalValueG += rec.lineTotalValueGrosze()
		sumTotalValueWithMarkupG += rec.lineTotalValueWithMarkupGrosze()
	}

	vatBps := int64(math.Round(vatRatePct * 100))
	sumTotalMarkupG := sumTotalValueWithMarkupG - sumTotalValueG
	sumVATG := roundDiv(sumTotalValueWithMarkupG*vatBps, 10000)
	sumTotalValueWithVATG := sumTotalValueWithMarkupG + sumVATG

	totals := Totals{
		SumTotalValue:           fromGrosze(sumTotalValueG),
		SumTotalMarkup:          fromGrosze(sumTotalMarkupG),
		SumTotalValueWithMarkup: fromGrosze(sumTotalValueWithMarkupG),
		SumVAT:                  fromGrosze(sumVATG),
		SumTotalValueWithVAT:    fromGrosze(sumTotalValueWithVATG),
	}

	return records, totals
}

func (app *Application) fetchAndPrepareDisplayData(ctx context.Context, userID int, vatRatePct float64) ([]DisplayRecord, float64, float64, float64, float64, error) {
	dbRecords, err := app.store.GetAll(ctx, userID)
	if err != nil {
		return nil, 0, 0, 0, 0, fmt.Errorf("failed to get all records: %w", err)
	}

	displayRecords, totals := dbRecordsToDisplayRecords(ctx, app.logger, dbRecords, vatRatePct)

	return displayRecords, totals.SumTotalValue, totals.SumTotalMarkup, totals.SumTotalValueWithMarkup, totals.SumTotalValueWithVAT, nil
}

func parseVATRate(raw string) (float64, error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if s == "" {
		return 0, fmt.Errorf("stawka VAT nie może być pusta")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("nieprawidłowa stawka VAT: wprowadź liczbę")
	}
	if v < 0 || v > 100 {
		return 0, fmt.Errorf("stawka VAT musi mieścić się w przedziale od 0 do 100%%")
	}
	return math.Round(v*100) / 100, nil
}

func (app *Application) userDefaultVATRate(ctx context.Context, userID int) float64 {
	raw, err := app.store.GetSetting(ctx, "default_vat_rate", userID)
	if err != nil || raw == "" {
		return defaultVATRate
	}
	rate, err := parseVATRate(raw)
	if err != nil {
		return defaultVATRate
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

func isPriceSpace(r rune) bool {
	return unicode.IsSpace(r) || unicode.Is(unicode.Zs, r)
}

func trimPriceSpaces(s string) string {
	return strings.TrimFunc(s, isPriceSpace)
}

func stripCurrencyToken(s string) string {
	lower := strings.ToLower(s)
	tokens := []string{"zł.", "zł", "zl.", "zl", "pln.", "pln"}
	for _, tok := range tokens {
		if strings.HasSuffix(lower, tok) {
			return trimPriceSpaces(lower[:len(lower)-len(tok)])
		}
	}
	for _, tok := range tokens {
		if strings.HasPrefix(lower, tok) {
			return trimPriceSpaces(lower[len(tok):])
		}
	}
	return lower
}

func isASCIIAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isValidGroupedInteger(s, sep string) bool {
	parts := strings.Split(s, sep)
	if len(parts) < 2 {
		return false
	}
	if len(parts[0]) < 1 || len(parts[0]) > 3 || !isASCIIAllDigits(parts[0]) {
		return false
	}
	for _, p := range parts[1:] {
		if len(p) != 3 || !isASCIIAllDigits(p) {
			return false
		}
	}
	return true
}

func parsePrice(raw string) (float64, error) {
	s := trimPriceSpaces(raw)
	if s == "" {
		return 0, fmt.Errorf("pusta wartość")
	}

	s = stripCurrencyToken(s)
	if s == "" {
		return 0, fmt.Errorf("brak liczby")
	}

	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !isPriceSpace(r) {
			b.WriteRune(r)
		}
	}
	s = b.String()

	if len(s) >= 3 && (strings.HasSuffix(s, ",-") || strings.HasSuffix(s, ".-")) {
		prev := s[len(s)-3]
		if prev >= '0' && prev <= '9' {
			s = s[:len(s)-2]
		}
	}

	sign := ""
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		sign = s[:1]
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("brak cyfr")
	}

	hasDot := strings.Contains(s, ".")
	hasComma := strings.Contains(s, ",")

	var normalized string
	switch {
	case hasDot && hasComma:
		lastDot := strings.LastIndexByte(s, '.')
		lastComma := strings.LastIndexByte(s, ',')
		var decSep, thouSep string
		var decIdx int
		if lastComma > lastDot {
			decSep, thouSep, decIdx = ",", ".", lastComma
		} else {
			decSep, thouSep, decIdx = ".", ",", lastDot
		}
		intPart := s[:decIdx]
		fracPart := s[decIdx+1:]
		if strings.Contains(intPart, decSep) || strings.Contains(fracPart, thouSep) || strings.Contains(fracPart, decSep) {
			return 0, fmt.Errorf("nieprawidłowe separatory")
		}
		if !isValidGroupedInteger(intPart, thouSep) {
			return 0, fmt.Errorf("nieprawidłowe grupowanie tysięcy")
		}
		if fracPart != "" && !isASCIIAllDigits(fracPart) {
			return 0, fmt.Errorf("nieprawidłowa część dziesiętna")
		}
		normalized = strings.ReplaceAll(intPart, thouSep, "") + "." + fracPart

	case hasComma:
		if strings.Count(s, ",") == 1 {
			normalized = strings.Replace(s, ",", ".", 1)
		} else if isValidGroupedInteger(s, ",") {
			normalized = strings.ReplaceAll(s, ",", "")
		} else {
			return 0, fmt.Errorf("nieprawidłowe separatory")
		}

	case hasDot:
		if strings.Count(s, ".") == 1 {
			normalized = s
		} else if isValidGroupedInteger(s, ".") {
			normalized = strings.ReplaceAll(s, ".", "")
		} else {
			return 0, fmt.Errorf("nieprawidłowe separatory")
		}

	default:
		normalized = s
	}

	dotIdx := strings.IndexByte(normalized, '.')
	if dotIdx == -1 {
		if !isASCIIAllDigits(normalized) {
			return 0, fmt.Errorf("nieprawidłowy format liczby")
		}
	} else {
		intPart := normalized[:dotIdx]
		fracPart := normalized[dotIdx+1:]
		if intPart == "" && fracPart == "" {
			return 0, fmt.Errorf("nieprawidłowy format liczby")
		}
		if intPart != "" && !isASCIIAllDigits(intPart) {
			return 0, fmt.Errorf("nieprawidłowy format liczby")
		}
		if fracPart != "" && !isASCIIAllDigits(fracPart) {
			return 0, fmt.Errorf("nieprawidłowy format liczby")
		}
	}

	v, err := strconv.ParseFloat(sign+normalized, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("nieprawidłowa liczba")
	}
	return v, nil
}

func parseAndCalculateNetValue(r *http.Request, vatRate float64) (float64, error) {
	valueNetRaw := trimPriceSpaces(r.FormValue("value_net"))
	valueGrossRaw := trimPriceSpaces(r.FormValue("value_gross"))
	valueSource := strings.TrimSpace(r.FormValue("value_source"))
	var valueFloat float64
	var err error

	parseGross := func() (float64, error) {
		valueGrossFloat, parseErr := parsePrice(valueGrossRaw)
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
		valueFloat, err = parsePrice(valueNetRaw)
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
	_, _ = w.Write(appFaviconSVG)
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

func currentUser(r *http.Request) *User {
	user, _ := r.Context().Value(userContextKey).(*User)
	return user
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

func generateQuoteNumber(userID int) string {
	var b [4]byte
	var suffix uint32
	if _, err := rand.Read(b[:]); err == nil {
		suffix = binary.BigEndian.Uint32(b[:]) % 1000000
	} else {
		suffix = uint32(time.Now().UnixNano() % 1000000)
	}
	return fmt.Sprintf("%s-%d-%06d", time.Now().In(warsawLoc).Format("20060102"), userID, suffix)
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

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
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

func defaultSettings() map[string]string {
	return map[string]string{
		"your_company_name":     os.Getenv("DEFAULT_COMPANY_NAME"),
		"client_company_name":   "Nazwa Firmy Klienta",
		"your_company_address":  os.Getenv("DEFAULT_COMPANY_ADDRESS"),
		"your_company_email":    os.Getenv("DEFAULT_COMPANY_EMAIL"),
		"your_company_phone":    "",
		"your_company_vat_id":   "",
		"default_vat_rate":      "23",
		"quote_footer":          "Dziękujemy za zaufanie. Zapraszamy do współpracy.",
		"quote_payment_details": "Płatność w terminie 14 dni od akceptacji oferty.",
	}
}

func newCookieStore(logger *slog.Logger) *sessions.CookieStore {
	sessionKey := os.Getenv("SESSION_KEY")
	var keyBytes []byte
	if sessionKey == "" {
		keyBytes = make([]byte, 32)
		if _, err := rand.Read(keyBytes); err != nil {
			logger.Error("Failed to generate random session key", slog.Any("error", err))
			os.Exit(1)
		}
		logger.Warn("SESSION_KEY environment variable not set; generated an ephemeral random key (sessions will reset on restart)")
	} else {
		keyBytes = []byte(sessionKey)
		if len(keyBytes) < 32 {
			logger.Warn("SESSION_KEY is less than 32 bytes; use a longer random key in production")
		}
	}

	cookieSecure := strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true") || os.Getenv("COOKIE_SECURE") == "1"

	store := sessions.NewCookieStore(keyBytes)
	store.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   0,
		HttpOnly: true,
		Secure:   cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}

	return store
}

func seedDefaultSettings(
	ctx context.Context,
	store *SQLiteRecordStore,
	logger *slog.Logger,
	userID int,
) {
	for key, value := range defaultSettings() {
		if err := store.SetSetting(ctx, key, value, userID); err != nil {
			logger.ErrorContext(
				ctx,
				"Could not create default setting",
				slog.Int("userID", userID),
				slog.String("key", key),
				slog.Any("error", err),
			)
		}
	}
}
