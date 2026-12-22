package i18n

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func groupDigits(digits string, sep string, minDigits int) string {
	if sep == "" || len(digits) < minDigits || len(digits) <= 3 {
		return digits
	}
	rem := len(digits) % 3
	if rem == 0 {
		rem = 3
	}
	var b strings.Builder
	b.Grow(len(digits) + (len(digits)-1)/3*len(sep))
	b.WriteString(digits[:rem])
	for i := rem; i < len(digits); i += 3 {
		b.WriteString(sep)
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

// Int formats an integer with locale-specific thousands grouping.
func (l *Localizer) Int(n int) string {
	f := l.Format()
	v := int64(n)
	neg := v < 0
	var digits string
	if neg {
		// Handle math.MinInt safely via unsigned conversion.
		digits = strconv.FormatUint(uint64(-v), 10)
	} else {
		digits = strconv.FormatInt(v, 10)
	}
	grouped := groupDigits(digits, f.ThousandsSep, f.MinGroupingDigits)
	if neg {
		return "-" + grouped
	}
	return grouped
}

// formatFixed formats a float rounded to 2 decimal places, returning negative sign flag,
// unsigned integer digits, and 2-digit fractional string.
func splitFixed2(v float64) (neg bool, intDigits string, fracDigits string) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	// Round to cents/grosze first so -0.001 normalizes cleanly to 0.00.
	rounded := math.Round(v * 100)
	if rounded == 0 {
		return false, "0", "00"
	}
	if rounded < 0 {
		neg = true
		rounded = -rounded
	}
	s := fmt.Sprintf("%.2f", rounded/100.0)
	parts := strings.SplitN(s, ".", 2)
	if len(parts) == 2 {
		return neg, parts[0], parts[1]
	}
	return neg, s, "00"
}

// Number formats a floating-point number with 2 decimal places and locale-specific grouping and decimal separator.
func (l *Localizer) Number(v float64) string {
	f := l.Format()
	neg, intDigits, fracDigits := splitFixed2(v)
	out := groupDigits(intDigits, f.ThousandsSep, f.MinGroupingDigits) + f.DecimalSep + fracDigits
	if neg {
		return "-" + out
	}
	return out
}

// InputNumber formats a floating-point number with 2 decimal places and the locale decimal separator, without thousands grouping.
func (l *Localizer) InputNumber(v float64) string {
	f := l.Format()
	neg, intDigits, fracDigits := splitFixed2(v)
	out := intDigits + f.DecimalSep + fracDigits
	if neg {
		return "-" + out
	}
	return out
}

// Money formats a monetary amount with 2 decimal places, locale grouping, and locale currency placement.
func (l *Localizer) Money(v float64) string {
	f := l.Format()
	neg, intDigits, fracDigits := splitFixed2(v)
	amt := groupDigits(intDigits, f.ThousandsSep, f.MinGroupingDigits) + f.DecimalSep + fracDigits

	var out string
	if f.CurrencyPosition == "prefix" {
		out = f.CurrencyCode + f.CurrencySpace + amt
	} else {
		out = amt + f.CurrencySpace + f.CurrencyCode
	}
	if neg {
		return "-" + out
	}
	return out
}

// PercentValue formats a percentage value rounded to 2 decimal places with trailing zeros stripped and locale decimal separator.
func (l *Localizer) PercentValue(v float64) string {
	f := l.Format()
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	rounded := math.Round(v*100) / 100
	if rounded == 0 {
		return "0"
	}
	neg := rounded < 0
	if neg {
		rounded = -rounded
	}
	s := strconv.FormatFloat(rounded, 'f', -1, 64)
	parts := strings.SplitN(s, ".", 2)
	intPart := groupDigits(parts[0], f.ThousandsSep, f.MinGroupingDigits)
	out := intPart
	if len(parts) == 2 && parts[1] != "" {
		out = intPart + f.DecimalSep + parts[1]
	}
	if neg {
		return "-" + out
	}
	return out
}

// Percent formats a percentage value with trailing zeros stripped and locale percent spacing.
func (l *Localizer) Percent(v float64) string {
	f := l.Format()
	return l.PercentValue(v) + f.PercentSpace + "%"
}

// PercentFixed formats a percentage value with 2 fixed decimal places and locale percent spacing.
func (l *Localizer) PercentFixed(v float64) string {
	f := l.Format()
	return l.Number(v) + f.PercentSpace + "%"
}

// Date formats a timestamp as a date in the localizer's timezone and locale layout.
func (l *Localizer) Date(t time.Time) string {
	f := l.Format()
	tz := time.UTC
	if l != nil && l.tz != nil {
		tz = l.tz
	}
	return t.In(tz).Format(f.DateLayout)
}

// DateTime formats a timestamp as a date and 24-hour time in the localizer's timezone and locale layout.
func (l *Localizer) DateTime(t time.Time) string {
	f := l.Format()
	tz := time.UTC
	if l != nil && l.tz != nil {
		tz = l.tz
	}
	return t.In(tz).Format(f.DateTimeLayout)
}
