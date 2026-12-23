package model

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	MaxItemLinkLength        = 2048
	MaxItemDescriptionLength = 4000
)

var ErrInvalidItemLink = errors.New("invalid item link")

// NormalizeItemLink trims, validates, and normalizes an optional item source URL.
// Only http and https URLs with valid hosts are allowed. Bare domains (such as
// "x-kom.pl/p/123" or "localhost:8080/item") are normalized with an https:// prefix.
func NormalizeItemLink(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if utf8.RuneCountInString(s) > MaxItemLinkLength {
		return "", ErrInvalidItemLink
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f {
			return "", ErrInvalidItemLink
		}
	}

	candidate := s
	if !strings.Contains(s, "://") {
		if idx := strings.IndexByte(s, ':'); idx > 0 {
			sep := strings.IndexAny(s, "/?#")
			if sep == -1 || idx < sep {
				afterColon := s[idx+1:]
				if sep != -1 {
					afterColon = s[idx+1 : sep]
				}
				if !isAllASCIIDigits(afterColon) {
					return "", ErrInvalidItemLink
				}
			}
		}
		candidate = "https://" + s
	}

	u, err := url.Parse(candidate)
	if err != nil {
		return "", ErrInvalidItemLink
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrInvalidItemLink
	}
	u.Scheme = scheme

	host := u.Hostname()
	if !isValidLinkHost(host) {
		return "", ErrInvalidItemLink
	}

	return u.String(), nil
}

func isAllASCIIDigits(s string) bool {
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

func isValidLinkHost(host string) bool {
	if host == "" {
		return false
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if net.ParseIP(host) != nil {
		return true
	}
	if !strings.Contains(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" {
			return false
		}
	}
	return true
}

// SafeItemLink returns the normalized http/https URL if valid, or an empty string.
func SafeItemLink(raw string) string {
	norm, err := NormalizeItemLink(raw)
	if err != nil {
		return ""
	}
	return norm
}

// ItemLinkLabel produces a compact display label for a clickable source link pill.
func ItemLinkLabel(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	norm, err := NormalizeItemLink(trimmed)
	if err != nil {
		return trimmed
	}
	u, err := url.Parse(norm)
	if err != nil {
		return trimmed
	}
	host := u.Host
	if strings.HasPrefix(strings.ToLower(host), "www.") {
		host = host[4:]
	}
	path := strings.TrimRight(u.Path, "/")
	if path != "" && path != "/" {
		return host + path
	}
	return host
}

// NormalizeItemDescription normalizes line endings, trims surrounding whitespace,
// and clamps the description to MaxItemDescriptionLength runes.
func NormalizeItemDescription(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > MaxItemDescriptionLength {
		return string(runes[:MaxItemDescriptionLength])
	}
	return s
}
