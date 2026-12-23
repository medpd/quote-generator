package server

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

var activityLabels = map[string]string{
	model.ActionAdd:          "Dodano",
	model.ActionEdit:         "Zmieniono",
	model.ActionDelete:       "Usunięto",
	model.ActionClear:        "Wyczyszczono szkic",
	model.ActionImport:       "Zaimportowano z Excela",
	model.ActionSaveQuote:    "Zapisano ofertę",
	model.ActionSaveVersion:  "Zapisano nową wersję oferty",
	model.ActionLoadQuote:    "Wczytano ofertę",
	model.ActionQuoteStatus:  "Zmieniono status oferty",
	model.ActionShareQuote:   "Udostępniono ofertę",
	model.ActionUnshareQuote: "Cofnięto udostępnienie",
}

var quoteStatusLabels = map[string]string{
	model.QuoteStatusActive:   "Aktywna",
	model.QuoteStatusWon:      "Wygrana",
	model.QuoteStatusArchived: "Zarchiwizowana",
}

func quoteStatusLabel(status string) string {
	if label, ok := quoteStatusLabels[status]; ok {
		return label
	}
	return quoteStatusLabels[model.QuoteStatusActive]
}

func formatPercent(v float64) string {
	rounded := math.Round(v*100) / 100
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

func templateFuncs(loc *time.Location) template.FuncMap {
	if loc == nil {
		loc = time.UTC
	}
	return template.FuncMap{
		"default": func(defValue, value any) any {
			v := fmt.Sprintf("%v", value)
			if v == "" || v == "0" || v == "<nil>" {
				return defValue
			}
			return value
		},
		"add": func(a, b int) int {
			return a + b
		},
		"mul": func(a, b float64) float64 {
			return a * b
		},
		"nl2br": func(v any) template.HTML {
			if v == nil {
				return ""
			}
			s, ok := v.(string)
			if !ok {
				s = fmt.Sprintf("%v", v)
			}
			escaped := template.HTMLEscapeString(s)
			escaped = strings.ReplaceAll(escaped, "\r\n", "\n")
			return template.HTML(strings.ReplaceAll(escaped, "\n", "<br>"))
		},
		"activityLabel": func(action string) string {
			if label, ok := activityLabels[action]; ok {
				return label
			}
			return action
		},
		"statusLabel":   quoteStatusLabel,
		"formatPercent": formatPercent,
		"formatTime": func(t time.Time) string {
			return t.In(loc).Format("02.01.2006 15:04")
		},
	}
}
