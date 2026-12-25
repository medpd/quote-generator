package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
)

// TemplatesFS contains all server-rendered HTML templates and partials.
//
//go:embed templates/*.html templates/partials/*.html
var TemplatesFS embed.FS

// AppCSS contains the compiled minified Tailwind stylesheet.
//
//go:embed static/app.css
var AppCSS []byte

// FaviconSVG contains the embedded SVG favicon.
//
//go:embed static/favicon.svg
var FaviconSVG []byte

func contentHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:12]
}

var (
	appCSSHash  = contentHash(AppCSS)
	appCSSETag  = `"` + appCSSHash + `"`
	appCSSURL   = "/static/app.css?v=" + appCSSHash
	faviconHash = contentHash(FaviconSVG)
	faviconETag = `"` + faviconHash + `"`
	faviconURL  = "/favicon.ico?v=" + faviconHash
)

// AppCSSHash returns the 12-char lowercase hex SHA-256 prefix of AppCSS.
func AppCSSHash() string { return appCSSHash }

// AppCSSETag returns the strong quoted ETag for AppCSS.
func AppCSSETag() string { return appCSSETag }

// AppCSSURL returns the versioned URL for AppCSS.
func AppCSSURL() string { return appCSSURL }

// FaviconHash returns the 12-char lowercase hex SHA-256 prefix of FaviconSVG.
func FaviconHash() string { return faviconHash }

// FaviconETag returns the strong quoted ETag for FaviconSVG.
func FaviconETag() string { return faviconETag }

// FaviconURL returns the versioned URL for FaviconSVG.
func FaviconURL() string { return faviconURL }
