package server

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"

	"github.com/medpd/quote-generator/internal/model"
	"github.com/medpd/quote-generator/web"
)

func formatPercent(v float64) string {
	rounded := math.Round(v*100) / 100
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"appCSSURL":  web.AppCSSURL,
		"faviconURL": web.FaviconURL,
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
		"sub": func(a, b int) int {
			return a - b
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
		"formatPercent": formatPercent,
		"safeHTTPURL":   model.SafeItemLink,
		"linkLabel":     model.ItemLinkLabel,
		"dict": func(values ...any) (map[string]any, error) {
			if len(values)%2 != 0 {
				return nil, fmt.Errorf("dict expects an even number of arguments, got %d", len(values))
			}
			m := make(map[string]any, len(values)/2)
			for i := 0; i < len(values); i += 2 {
				key, ok := values[i].(string)
				if !ok {
					return nil, fmt.Errorf("dict keys must be strings, got %T", values[i])
				}
				m[key] = values[i+1]
			}
			return m, nil
		},
	}
}
