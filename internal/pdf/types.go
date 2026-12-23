package pdf

import (
	"fmt"
	"strings"
	"time"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
)

// Layout identifies a built-in native PDF visual template.
type Layout string

const (
	LayoutModern  Layout = "modern"
	LayoutClassic Layout = "classic"
)

// ParseLayout parses and validates a layout identifier.
// An empty string resolves to LayoutModern.
func ParseLayout(raw string) (Layout, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(LayoutModern):
		return LayoutModern, true
	case string(LayoutClassic):
		return LayoutClassic, true
	default:
		return "", false
	}
}

// ColumnVisibility toggles optional columns and fields in the generated quote PDF.
type ColumnVisibility struct {
	HideUnitNet   bool
	HideUnitGross bool
	HideLineNet   bool
	HideLineGross bool
	HideWarranty  bool
	HideSubject   bool
}

// ParseHiddenColumns parses a comma-separated allowlist of column/field keys to hide.
// Empty entries are ignored; any unrecognized token returns an error.
func ParseHiddenColumns(raw string) (ColumnVisibility, error) {
	var vis ColumnVisibility
	if strings.TrimSpace(raw) == "" {
		return vis, nil
	}
	for _, part := range strings.Split(raw, ",") {
		key := strings.ToLower(strings.TrimSpace(part))
		if key == "" {
			continue
		}
		switch key {
		case "unit_net":
			vis.HideUnitNet = true
		case "unit_gross":
			vis.HideUnitGross = true
		case "line_net":
			vis.HideLineNet = true
		case "line_gross":
			vis.HideLineGross = true
		case "warranty":
			vis.HideWarranty = true
		case "subject":
			vis.HideSubject = true
		default:
			return ColumnVisibility{}, fmt.Errorf("unknown column key %q", part)
		}
	}
	return vis, nil
}

// HiddenKeys returns the canonical comma-separated list of hidden column/field keys,
// matching ParseHiddenColumns.
func (v ColumnVisibility) HiddenKeys() string {
	var keys []string
	if v.HideUnitNet {
		keys = append(keys, "unit_net")
	}
	if v.HideUnitGross {
		keys = append(keys, "unit_gross")
	}
	if v.HideLineNet {
		keys = append(keys, "line_net")
	}
	if v.HideLineGross {
		keys = append(keys, "line_gross")
	}
	if v.HideWarranty {
		keys = append(keys, "warranty")
	}
	if v.HideSubject {
		keys = append(keys, "subject")
	}
	return strings.Join(keys, ",")
}

// SellerInfo holds the issuing company details and document terms rendered in the PDF.
type SellerInfo struct {
	Name           string
	Address        string
	Email          string
	Phone          string
	VatID          string
	Footer         string
	PaymentDetails string
}

// Document contains all inputs required to render a quote PDF without HTTP or DB access.
type Document struct {
	Layout     Layout
	Localizer  *i18n.Localizer
	Quote      *model.Quote
	Items      []model.DisplayRecord
	Totals     model.Totals
	VATRatePct float64 // Percentage value such as 23.0 (not 0.23).
	Seller     SellerInfo
	IssueDate  time.Time
	ValidUntil time.Time
	Columns    ColumnVisibility
}

func (d Document) localizer() *i18n.Localizer {
	if d.Localizer != nil {
		return d.Localizer
	}
	return i18n.Default().Localizer(i18n.DefaultLang, time.UTC)
}
