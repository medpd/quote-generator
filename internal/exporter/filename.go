package exporter

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// BuildFilename builds a sanitized Excel (.xlsx) filename using the localized prefix,
// quote number (or ID), and optional version suffix when exporting a historical version.
func BuildFilename(doc QuoteDocument) string {
	loc := doc.localizer()
	prefix := sanitizeFilenamePart(loc.T("export_excel.filename_prefix"))
	if prefix == "" {
		prefix = "Quote"
	}

	ident := "quote"
	if doc.Quote != nil {
		if qn := sanitizeFilenamePart(doc.Quote.QuoteNumber); qn != "" {
			ident = qn
		} else if doc.Quote.ID > 0 {
			ident = fmt.Sprintf("%d", doc.Quote.ID)
		}
	}

	versionSuffix := ""
	if doc.RequestedVersion > 0 {
		versionSuffix = fmt.Sprintf("_v%d", doc.RequestedVersion)
	}

	return prefix + "_" + ident + versionSuffix + ".xlsx"
}

// ContentDisposition formats a safe attachment Content-Disposition header with an
// ASCII fallback filename and an RFC 5987 UTF-8 filename* parameter.
func ContentDisposition(filename string) string {
	cleanUTF8 := sanitizeFilenamePart(strings.TrimSuffix(filename, ".xlsx"))
	if cleanUTF8 == "" {
		cleanUTF8 = "quote"
	}
	cleanUTF8 += ".xlsx"

	ascii := toASCIIFilename(cleanUTF8)
	// RFC 5987 attr-char encoding: PathEscape encodes spaces as %20 (unlike QueryEscape).
	encoded := url.PathEscape(cleanUTF8)
	encoded = strings.ReplaceAll(encoded, "'", "%27")
	encoded = strings.ReplaceAll(encoded, "(", "%28")
	encoded = strings.ReplaceAll(encoded, ")", "%29")
	encoded = strings.ReplaceAll(encoded, "*", "%2A")

	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, encoded)
}

func sanitizeFilenamePart(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lastUnderscore := false
	for _, r := range strings.TrimSpace(s) {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\'' || r == '\\' || r == '/' || r == ':' || r == '*' || r == '?' || r == '<' || r == '>' || r == '|' || r == ';' {
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
			}
			continue
		}
		if unicode.IsSpace(r) {
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
			}
			continue
		}
		b.WriteRune(r)
		lastUnderscore = (r == '_')
	}
	return strings.Trim(b.String(), "._- ")
}

func toASCIIFilename(name string) string {
	base := strings.TrimSuffix(name, ".xlsx")
	replacer := strings.NewReplacer(
		"ą", "a", "Ą", "A",
		"ć", "c", "Ć", "C",
		"ę", "e", "Ę", "E",
		"ł", "l", "Ł", "L",
		"ń", "n", "Ń", "N",
		"ó", "o", "Ó", "O",
		"ś", "s", "Ś", "S",
		"ź", "z", "Ź", "Z",
		"ż", "z", "Ż", "Z",
	)
	base = replacer.Replace(base)

	var b strings.Builder
	b.Grow(len(base))
	for i := 0; i < len(base); i++ {
		c := base[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			b.WriteByte(c)
		} else if c >= 0x20 && c < 0x7f && b.Len() > 0 {
			b.WriteByte('_')
		}
	}
	cleaned := strings.Trim(b.String(), "._-")
	if cleaned == "" {
		cleaned = "quote"
	}
	return cleaned + ".xlsx"
}
