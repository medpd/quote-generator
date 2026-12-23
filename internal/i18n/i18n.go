package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

const DefaultLang = "pl"

//go:embed locales/*.json
var localesFS embed.FS

// FormatConfig defines locale-specific number, currency, percentage, and date formatting rules.
type FormatConfig struct {
	DecimalSep        string `json:"decimal_sep"`
	ThousandsSep      string `json:"thousands_sep"`
	MinGroupingDigits int    `json:"min_grouping_digits"`
	CurrencyCode      string `json:"currency_code"`
	CurrencyPosition  string `json:"currency_position"` // "prefix" or "suffix"
	CurrencySpace     string `json:"currency_space"`
	PercentSpace      string `json:"percent_space"`
	DateLayout        string `json:"date_layout"`
	DateTimeLayout    string `json:"datetime_layout"`
	JSDateFormat      string `json:"js_date_format"`
}

// LanguageOption describes a selectable language shown in UI language switchers.
type LanguageOption struct {
	Code       string
	Name       string
	NativeName string
	Order      int
}

// Locale represents a complete language definition loaded from a JSON file.
type Locale struct {
	Code       string            `json:"code"`
	Name       string            `json:"name"`
	NativeName string            `json:"native_name"`
	Order      int               `json:"order"`
	PluralRule string            `json:"plural_rule"` // "polish", "one_other", "french"
	Format     FormatConfig      `json:"format"`
	Messages   map[string]string `json:"messages"`
}

// Bundle holds all loaded locales discovered from a filesystem.
type Bundle struct {
	defaultLang string
	locales     map[string]*Locale
	options     []LanguageOption
}

var (
	defaultOnce   sync.Once
	defaultBundle *Bundle
	defaultErr    error
)

// Default returns the embedded singleton Bundle initialized from locales/*.json.
func Default() *Bundle {
	defaultOnce.Do(func() {
		defaultBundle, defaultErr = NewBundleFromFS(localesFS)
		if defaultErr != nil {
			panic(fmt.Sprintf("i18n: failed to load embedded locales: %v", defaultErr))
		}
	})
	return defaultBundle
}

// NewBundleFromFS discovers and loads all locales/*.json files from fsys.
// Adding a new language requires only adding a new JSON file under locales/.
func NewBundleFromFS(fsys fs.FS) (*Bundle, error) {
	matches, err := fs.Glob(fsys, "locales/*.json")
	if err != nil {
		return nil, fmt.Errorf("glob locales: %w", err)
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("no locale files found matching locales/*.json")
	}

	b := &Bundle{
		defaultLang: DefaultLang,
		locales:     make(map[string]*Locale, len(matches)),
		options:     make([]LanguageOption, 0, len(matches)),
	}

	for _, path := range matches {
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return nil, fmt.Errorf("read locale %s: %w", path, err)
		}
		var loc Locale
		if err := json.Unmarshal(data, &loc); err != nil {
			return nil, fmt.Errorf("parse locale %s: %w", path, err)
		}
		code := normalizeLangCode(loc.Code)
		if code == "" {
			return nil, fmt.Errorf("locale %s has empty code", path)
		}
		if _, exists := b.locales[code]; exists {
			return nil, fmt.Errorf("duplicate locale code %q in %s", code, path)
		}
		loc.Code = code
		if loc.Name == "" {
			loc.Name = code
		}
		if loc.NativeName == "" {
			loc.NativeName = loc.Name
		}
		order := loc.Order
		if order == 0 {
			order = 100
		}
		if loc.Format.MinGroupingDigits <= 0 {
			loc.Format.MinGroupingDigits = 4
		}
		if loc.Format.DecimalSep == "" {
			loc.Format.DecimalSep = "."
		}
		if loc.Format.CurrencyPosition != "prefix" && loc.Format.CurrencyPosition != "suffix" {
			loc.Format.CurrencyPosition = "suffix"
		}
		if loc.Format.DateLayout == "" {
			loc.Format.DateLayout = "2006-01-02"
		}
		if loc.Format.DateTimeLayout == "" {
			loc.Format.DateTimeLayout = "2006-01-02 15:04"
		}
		if loc.Format.JSDateFormat == "" {
			loc.Format.JSDateFormat = "YYYY-MM-DD"
		}
		if loc.PluralRule == "" {
			loc.PluralRule = "one_other"
		}
		if loc.Messages == nil {
			loc.Messages = map[string]string{}
		}

		b.locales[code] = &loc
		b.options = append(b.options, LanguageOption{
			Code:       code,
			Name:       loc.Name,
			NativeName: loc.NativeName,
			Order:      order,
		})
	}

	sort.Slice(b.options, func(i, j int) bool {
		if b.options[i].Order != b.options[j].Order {
			return b.options[i].Order < b.options[j].Order
		}
		return b.options[i].Code < b.options[j].Code
	})

	if _, ok := b.locales[b.defaultLang]; !ok {
		b.defaultLang = b.options[0].Code
	}

	return b, nil
}

func normalizeLangCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, "_", "-")
	return code
}

func primarySubtag(code string) string {
	if idx := strings.IndexByte(code, '-'); idx >= 0 {
		return code[:idx]
	}
	return code
}

// SupportedLanguages returns a copy of all loaded language options in display order.
func (b *Bundle) SupportedLanguages() []LanguageOption {
	if b == nil {
		return nil
	}
	out := make([]LanguageOption, len(b.options))
	copy(out, b.options)
	return out
}

// IsSupported reports whether code matches a loaded locale exactly.
func (b *Bundle) IsSupported(code string) bool {
	if b == nil {
		return false
	}
	_, ok := b.locales[normalizeLangCode(code)]
	return ok
}

// Resolve normalizes code, strips region subtags if needed, and falls back to defaultLang.
func (b *Bundle) Resolve(code string) string {
	if b == nil {
		return DefaultLang
	}
	norm := normalizeLangCode(code)
	if norm != "" {
		if _, ok := b.locales[norm]; ok {
			return norm
		}
		base := primarySubtag(norm)
		if _, ok := b.locales[base]; ok {
			return base
		}
	}
	return b.defaultLang
}

type acceptLangEntry struct {
	tag   string
	q     float64
	order int
}

// MatchAcceptLanguage parses an RFC 9110 Accept-Language header and returns the
// highest-priority supported locale code.
func (b *Bundle) MatchAcceptLanguage(header string) (string, bool) {
	if b == nil || strings.TrimSpace(header) == "" {
		return "", false
	}

	var entries []acceptLangEntry
	for idx, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		segs := strings.Split(part, ";")
		tag := normalizeLangCode(segs[0])
		if tag == "" || tag == "*" {
			continue
		}
		q := 1.0
		valid := true
		for _, param := range segs[1:] {
			param = strings.TrimSpace(param)
			if strings.HasPrefix(strings.ToLower(param), "q=") {
				rawQ := strings.TrimSpace(param[2:])
				parsed, err := strconv.ParseFloat(rawQ, 64)
				if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 || parsed > 1 {
					valid = false
					break
				}
				q = parsed
			}
		}
		if !valid || q <= 0 {
			continue
		}
		entries = append(entries, acceptLangEntry{tag: tag, q: q, order: idx})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].q != entries[j].q {
			return entries[i].q > entries[j].q
		}
		return entries[i].order < entries[j].order
	})

	for _, e := range entries {
		if _, ok := b.locales[e.tag]; ok {
			return e.tag, true
		}
		base := primarySubtag(e.tag)
		if _, ok := b.locales[base]; ok {
			return base, true
		}
	}
	return "", false
}

// Localizer returns a Localizer bound to the resolved locale and timezone.
func (b *Bundle) Localizer(lang string, tz *time.Location) *Localizer {
	if b == nil {
		b = Default()
	}
	if tz == nil {
		tz = time.UTC
	}
	code := b.Resolve(lang)
	return &Localizer{
		bundle: b,
		locale: b.locales[code],
		tz:     tz,
	}
}

// Localizer formats messages, numbers, currency, percentages, and timestamps for a single locale.
type Localizer struct {
	bundle *Bundle
	locale *Locale
	tz     *time.Location
}

// Lang returns the active locale code.
func (l *Localizer) Lang() string {
	if l == nil || l.locale == nil {
		return DefaultLang
	}
	return l.locale.Code
}

// Format returns the active locale's FormatConfig.
func (l *Localizer) Format() FormatConfig {
	if l == nil || l.locale == nil {
		return Default().Localizer(DefaultLang, nil).locale.Format
	}
	return l.locale.Format
}

// T looks up a translation key in the active locale, falling back to en, then pl, then the key itself.
func (l *Localizer) T(key string) string {
	if l == nil || l.locale == nil {
		return key
	}
	if msg, ok := l.locale.Messages[key]; ok {
		return msg
	}
	if l.bundle != nil {
		for _, fb := range []string{"en", "pl", l.bundle.defaultLang} {
			if loc, ok := l.bundle.locales[fb]; ok {
				if msg, ok := loc.Messages[key]; ok {
					return msg
				}
			}
		}
	}
	return key
}

// Tf formats a translated message using fmt.Sprintf.
func (l *Localizer) Tf(key string, args ...any) string {
	return fmt.Sprintf(l.T(key), args...)
}

func pluralCategory(rule string, n int) string {
	if n < 0 {
		n = -n
	}
	switch rule {
	case "polish":
		if n == 1 {
			return "one"
		}
		mod10 := n % 10
		mod100 := n % 100
		if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
			return "few"
		}
		return "many"
	case "french":
		if n == 0 || n == 1 {
			return "one"
		}
		return "other"
	default: // "one_other"
		if n == 1 {
			return "one"
		}
		return "other"
	}
}

// Tn selects the locale-appropriate plural message key (keyPrefix.<category>) and formats it with the localized integer count.
func (l *Localizer) Tn(keyPrefix string, count int) string {
	if l == nil || l.locale == nil {
		return keyPrefix
	}
	cat := pluralCategory(l.locale.PluralRule, count)
	candidates := []string{
		keyPrefix + "." + cat,
		keyPrefix + ".other",
		keyPrefix + ".many",
		keyPrefix + ".one",
	}
	for _, k := range candidates {
		if msg, ok := l.locale.Messages[k]; ok {
			return fmt.Sprintf(msg, l.Int(count))
		}
	}
	return l.T(candidates[0])
}

// StatusLabel returns the localized label for a quote status, defaulting to active.
func (l *Localizer) StatusLabel(status string) string {
	switch status {
	case model.QuoteStatusWon:
		return l.T("status.won")
	case model.QuoteStatusArchived:
		return l.T("status.archived")
	default:
		return l.T("status.active")
	}
}

// SharePermissionLabel returns the localized label for a quote share permission.
func (l *Localizer) SharePermissionLabel(permission string) string {
	if permission == model.SharePermissionEdit {
		return l.T("share.permission_edit")
	}
	return l.T("share.permission_view")
}

// ActivityLabel returns the localized label for an activity log action, or the raw action if unknown.
func (l *Localizer) ActivityLabel(action string) string {
	key := "activity." + action
	if l != nil && l.locale != nil {
		if msg, ok := l.locale.Messages[key]; ok {
			return msg
		}
	}
	if l != nil && l.bundle != nil {
		for _, fb := range []string{"en", "pl"} {
			if loc, ok := l.bundle.locales[fb]; ok {
				if msg, ok := loc.Messages[key]; ok {
					return msg
				}
			}
		}
	}
	return action
}

// JSFormatConfig returns a JSON-friendly map of formatting rules for inline browser scripts.
func (l *Localizer) JSFormatConfig() map[string]any {
	f := l.Format()
	return map[string]any{
		"lang":              l.Lang(),
		"decimalSep":        f.DecimalSep,
		"thousandsSep":      f.ThousandsSep,
		"minGroupingDigits": f.MinGroupingDigits,
		"currencyCode":      f.CurrencyCode,
		"currencyPosition":  f.CurrencyPosition,
		"currencySpace":     f.CurrencySpace,
		"percentSpace":      f.PercentSpace,
		"dateFormat":        f.JSDateFormat,
	}
}
