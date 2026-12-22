# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.1](https://github.com/medpd/quote-generator/compare/v1.0.0...v1.0.1) (2026-12-22)


### Bug Fixes

* check error returns and remove unused test helpers ([b1c3cf1](https://github.com/medpd/quote-generator/commit/b1c3cf1fd08a7af43b8b9e7e18f726160effca7a))
* handle remaining unchecked Close and Fprint errors ([2c568a4](https://github.com/medpd/quote-generator/commit/2c568a4c9c79dde14364476efdf87bb17a341997))
* handle remaining unchecked Close and Fprint errors ([30c445f](https://github.com/medpd/quote-generator/commit/30c445f785be1b1147ac7fe5174aa5e92fac83fe))
* handle remaining unchecked error returns for errcheck ([7d737db](https://github.com/medpd/quote-generator/commit/7d737db00517e75770e5bf9f483720d76e55260d))

## [1.0.0] - 2026-12-21

### Added
- First public open-source release under GNU GPL v2.0 (or later).
- Quote draft editor with net/gross calculation, integer *grosze* arithmetic, configurable default & per-quote VAT rates, Polish currency/number input parsing, drag-and-drop line reordering, and activity log.
- Quote versioning (`v1`, `v2`, …), status workflow (`active`, `won`, `archived` with edit protection), quote duplication, and CSV export with formula-injection protection.
- Excel (`.xlsx` / `.xlsm`) quote import with multi-sheet detection, preview modal, and `.xlsx` template download.
- Classic and Modern Editorial print templates with interactive date pickers and `@media print` styling.
- Multi-user authentication, admin panel (user management, registration toggle, quote import), and dark/light theme switcher.
- Single-binary asset embedding (`//go:embed` for HTML templates, compiled Tailwind CSS, and SVG favicon).
- Security hardening: random ephemeral `SESSION_KEY` fallback, random one-time initial admin password logged once when `DEFAULT_ADMIN_PASSWORD` is unset, HTTP security headers, per-IP rate limiting on `/login` and `/signup`, same-origin CSRF protection, and 8-character minimum password length.
- Configurable `TZ` environment variable (default `Europe/Warsaw`), `.env.example`, named-volume `docker-compose.yml`, and GitHub Actions CI/CD workflows.
