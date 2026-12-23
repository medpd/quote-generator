package model

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"unicode"
)

func ToGrosze(v float64) int64 {
	return int64(math.Round(v * 100))
}

func FromGrosze(g int64) float64 {
	return float64(g) / 100.0
}

// RoundDiv divides num by den with round-half-away-from-zero semantics.
func RoundDiv(num, den int64) int64 {
	if num >= 0 {
		return (num + den/2) / den
	}
	return (num - den/2) / den
}

func DBRecordsToDisplayRecords(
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
			ID:          dbRec.ID,
			Name:        dbRec.Name,
			Value:       valueFloat,
			Quantity:    dbRec.Quantity,
			Markup:      markupFloat,
			VATRate:     vatRatePct,
			Comments:    dbRec.Comments,
			Gwarancja:   dbRec.Gwarancja,
			Description: dbRec.Description,
			Link:        dbRec.Link,
		}

		records = append(records, rec)

		sumTotalValueG += rec.lineTotalValueGrosze()
		sumTotalValueWithMarkupG += rec.lineTotalValueWithMarkupGrosze()
	}

	vatBps := int64(math.Round(vatRatePct * 100))
	sumTotalMarkupG := sumTotalValueWithMarkupG - sumTotalValueG
	sumVATG := RoundDiv(sumTotalValueWithMarkupG*vatBps, 10000)
	sumTotalValueWithVATG := sumTotalValueWithMarkupG + sumVATG

	totals := Totals{
		SumTotalValue:           FromGrosze(sumTotalValueG),
		SumTotalMarkup:          FromGrosze(sumTotalMarkupG),
		SumTotalValueWithMarkup: FromGrosze(sumTotalValueWithMarkupG),
		SumVAT:                  FromGrosze(sumVATG),
		SumTotalValueWithVAT:    FromGrosze(sumTotalValueWithVATG),
	}

	return records, totals
}

var (
	ErrVATRateEmpty      = errors.New("stawka VAT nie może być pusta")
	ErrVATRateInvalid    = errors.New("nieprawidłowa stawka VAT: wprowadź liczbę")
	ErrVATRateOutOfRange = errors.New("stawka VAT musi mieścić się w przedziale od 0 do 100%")
)

func ParseVATRate(raw string) (float64, error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if s == "" {
		return 0, ErrVATRateEmpty
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, ErrVATRateInvalid
	}
	if v < 0 || v > 100 {
		return 0, ErrVATRateOutOfRange
	}
	return math.Round(v*100) / 100, nil
}

func isPriceSpace(r rune) bool {
	return unicode.IsSpace(r) || unicode.Is(unicode.Zs, r)
}

func TrimPriceSpaces(s string) string {
	return strings.TrimFunc(s, isPriceSpace)
}

func stripCurrencyToken(s string) string {
	lower := strings.ToLower(s)
	tokens := []string{"zł.", "zł", "zl.", "zl", "pln.", "pln"}
	for _, tok := range tokens {
		if strings.HasSuffix(lower, tok) {
			return TrimPriceSpaces(lower[:len(lower)-len(tok)])
		}
	}
	for _, tok := range tokens {
		if strings.HasPrefix(lower, tok) {
			return TrimPriceSpaces(lower[len(tok):])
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

func ParsePrice(raw string) (float64, error) {
	s := TrimPriceSpaces(raw)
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
