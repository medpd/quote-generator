package pdf

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// BuildFilename builds a sanitized PDF filename using the localized prefix, quote number (or ID),
// and optional version suffix.
func BuildFilename(doc Document) string {
	loc := doc.localizer()
	prefix := sanitizeFilenamePart(loc.T("pdf.filename_prefix"))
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

	name := prefix + "_" + ident
	if doc.Quote != nil && doc.Quote.Version > 1 {
		name += fmt.Sprintf("_v%d", doc.Quote.Version)
	}
	return name + ".pdf"
}

// ContentDisposition formats a safe Content-Disposition header with an ASCII fallback
// filename and an RFC 5987 UTF-8 filename* parameter.
func ContentDisposition(disposition, filename string) string {
	disp := strings.ToLower(strings.TrimSpace(disposition))
	if disp != "inline" {
		disp = "attachment"
	}

	cleanUTF8 := sanitizeFilenamePart(strings.TrimSuffix(filename, ".pdf"))
	if cleanUTF8 == "" {
		cleanUTF8 = "quote"
	}
	cleanUTF8 += ".pdf"

	ascii := toASCIIFilename(cleanUTF8)
	// RFC 5987 attr-char encoding: PathEscape encodes spaces as %20 (unlike QueryEscape).
	encoded := url.PathEscape(cleanUTF8)
	encoded = strings.ReplaceAll(encoded, "'", "%27")
	encoded = strings.ReplaceAll(encoded, "(", "%28")
	encoded = strings.ReplaceAll(encoded, ")", "%29")
	encoded = strings.ReplaceAll(encoded, "*", "%2A")

	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, disp, ascii, encoded)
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
	base := strings.TrimSuffix(name, ".pdf")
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
	return cleaned + ".pdf"
}
