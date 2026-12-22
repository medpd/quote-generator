package web

import "embed"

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
