# Generator Ofert (`quote-generator`)

A lightweight, self-hosted web application for creating, versioning, managing, and printing B2B sales quotes. Built with Go, SQLite, and embedded Tailwind CSS as a single standalone binary or minimal Alpine Docker image.

> **Language note:** The application supports **Polish** (`pl`, default) and **English** (`en`) across the web interface, print templates, validation messages, CSV exports, and Excel import/templates, with locale-appropriate number, currency, percentage, and date formatting (Polish rules follow Alingua.pl: comma decimal separator, non-breaking space grouping for >4 integer digits, suffix `PLN` with NBSP). Adding a new language requires dropping a single JSON file under `internal/i18n/locales/`.

## Features

- **Multi-Language (i18n) & Locale Formatting**
  - Built-in **Polish (`pl`)** and **English (`en`)** switcher in the navbar, auth pages, print toolbars, and user settings (persisted per user in SQLite and via cookie, with `Accept-Language` auto-detection and `DEFAULT_LANGUAGE` fallback).
  - Locale-accurate formatting for numbers, currency, percentages, plurals, and 24-hour dates across UI tables, live net/gross calculators, print views, and CSV exports.
  - Extensible JSON locale registry (`internal/i18n/locales/*.json`) auto-discovered at build time.
- **Quote Draft Editor**
  - Net and gross unit price entry with automatic conversion, Polish currency/number input tolerance (spaces, `zł`, `PLN`, comma/dot decimals), and exact integer *grosze* arithmetic (eliminating `0.01` rounding discrepancies).
  - Per-item quantity, percentage markup (`marża`), warranty (`gwarancja`), and notes.
  - Configurable default VAT rate in user settings plus per-quote VAT override (`0%–100%`).
  - Drag-and-drop line-item reordering and per-user activity log.
- **Client Directory & Customer Profiles**
  - Per-user searchable directory (`/clients`) storing company name, Tax/VAT ID (NIP), multi-line address, contact person, email, phone, and private internal notes (never printed on quotes or PDFs).
  - Quick client picker and optional save-to-directory checkbox in the draft editor, immutable client snapshots on every quote and version, quote-list filtering (`/quotes?client_id=<id>`), extra CSV export columns, and opt-in one-click import from legacy quotes.
- **Quote Lifecycle & Versioning**
  - Automatic unique quote numbers (`YYYYMMDD-<userID>-<random>`).
  - Status workflow: **Active** (`active`), **Won** (`won`), and **Archived** (`archived` — protected against accidental edits).
  - Automatic version history (`v1`, `v2`, …) when saving changes under the same quote name, with full version browsing and historical print rendering.
  - One-click quote duplication and full CSV export (with spreadsheet formula-injection sanitization).
- **Excel (`.xlsx` / `.xlsm`) Import & Export**
  - Downloadable ready-to-use `.xlsx` template (`/import/template.xlsx`).
  - Multi-sheet upload preview supporting both simple tabular sheets and multi-row *Kalkulator* margin spreadsheets, with append or replace-draft modes and ZIP-bomb protection.
  - Single-quote Excel export (`/export-quote-excel`) generating a formula-driven two-sheet `.xlsx` workbook (line items compatible with lossless re-import plus a localized summary sheet with client/seller details, VAT rate, and totals), including historical version and language query support.
- **Interactive PDF Preview & Native Server-Side PDF Export**
  - Dedicated **PDF Preview & Export** page (`/pdf-quote`) with a live embedded PDF preview, template switcher (**Modern** / **Classic**), PDF-only language selector, issue/valid-until date pickers, column-visibility toggles (unit net/gross, line net/gross, warranty), reset-to-defaults, open-in-new-tab, and download actions.
  - Pure-Go server-side PDF export (`/export-quote-pdf`) powered by `github.com/signintech/gopdf` with embedded **Liberation Sans** fonts (SIL OFL 1.1, full Polish/English glyph coverage and tabular numerals), font subsetting, repeating table headers, exact `Page X of Y` running footers, historical version export, and a configurable default layout in user settings.
  - Legacy HTML print views **Classic** (`/print-quote`) and **Modern Editorial** (`/print-quote-alt`) remain accessible via direct URL.
- **Multi-User & Admin Panel**
  - Live quote sharing between registered users with **View** (print, PDF, version history, copy to own quotes) and **Edit** (collaborative versioning and status updates while preserving ownership) permissions, share management UI (`/share-quote`), and a **Shared with me** tab (`/quotes?scope=shared`).
  - Dashboard with revenue, markup, status counts, and active draft overview.
  - User management (create/delete users, password resets, admin promotion, toggle open self-registration) and cross-user quote import.
  - Light and dark mode toggle.
- **Single-Binary Deployment**
  - HTML templates, minified Tailwind CSS, and SVG favicon are embedded directly into the Go binary via `//go:embed`.
  - Runs as a non-root user in Docker with built-in `/health` endpoint.

## Quick Start (Docker Compose)

1. Clone the repository and create your `.env` file:

   ```bash
   git clone https://github.com/medpd/quote-generator.git
   cd quote-generator
   cp .env.example .env
   ```

2. Generate a random `SESSION_KEY` and add it to `.env`:

   ```bash
   openssl rand -hex 32
   ```

3. Start the container (either building locally or using the published multi-arch GHCR image):

   ```bash
   # Build locally from source:
   docker compose up -d --build
   ```

   Or pull the prebuilt multi-architecture (`linux/amd64`, `linux/arm64`) image from GitHub Container Registry by switching `build: .` to `image: ghcr.io/medpd/quote-generator:latest` in `docker-compose.yml` and running:

   ```bash
   docker compose pull && docker compose up -d
   ```

4. Check the initial admin password (if you left `DEFAULT_ADMIN_PASSWORD` empty, a random one-time password is logged once on first boot):

   ```bash
   docker compose logs app | grep -i "admin"
   ```

5. Open `http://localhost:8080`, log in, and change the admin password under **Ustawienia** (Settings).

### Deploying Behind a Reverse Proxy (HTTPS)

When running behind Nginx, Caddy, Traefik, or another TLS-terminating reverse proxy:

- Set `COOKIE_SECURE=true` in `.env` so session cookies are only transmitted over HTTPS.
- Forward the original `Host` header so same-origin CSRF checks (`Origin` / `Sec-Fetch-Site`) match your public domain.
- Back up the `quote_data` Docker volume (or SQLite file at `DB_PATH`) regularly.

## Running Locally (Go)

### Prerequisites

- Go **1.26+**
- C compiler (`gcc` / `clang`) for CGO (`github.com/mattn/go-sqlite3`)
- Node.js / `npx` *(only required if modifying Tailwind classes in HTML templates or `web/static/input.css`)*

### Commands

```bash
# Run locally using ./data.db
make run

# Run all tests with race detector
make test

# Check formatting, go vet, and golangci-lint
make lint

# Rebuild minified Tailwind CSS after template/style edits
make css

# Build standalone binary
make build
```

## Configuration (Environment Variables)

| Variable | Default | Description |
| --- | --- | --- |
| `SESSION_KEY` | *(random ephemeral key)* | Secret key (32+ bytes recommended) for signing session cookies. Always set a persistent value in production. |
| `COOKIE_SECURE` | `false` | Set to `true` or `1` when serving over HTTPS. |
| `ADDR` | `:8080` | HTTP listen address. |
| `DB_PATH` | `/data/data.db` | Path to the SQLite database file (`make run` defaults to `./data.db`). |
| `TZ` | `Europe/Warsaw` | Timezone used for quote numbers, timestamps, and CSV exports. |
| `DEFAULT_LANGUAGE` | `pl` | Fallback UI language (`pl`, `en`, or any added locale) when no user setting, cookie, or `Accept-Language` matches. |
| `LOG_LEVEL` | `info` | JSON log level: `debug`, `info`, `warn`, or `error`. |
| `DEFAULT_ADMIN_EMAIL` | `admin@example.com` | Email for the initial admin user (seeded only when no admin exists). |
| `DEFAULT_ADMIN_PASSWORD` | *(generated once)* | Password for the initial admin user. If unset, a random password is generated and logged once on first startup. |
| `DEFAULT_COMPANY_NAME` | `""` | Optional default company name seeded for newly created users. |
| `DEFAULT_COMPANY_ADDRESS` | `""` | Optional default company address seeded for newly created users. |
| `DEFAULT_COMPANY_EMAIL` | `""` | Optional default company email seeded for newly created users. |

## Adding a New Language

Locales are auto-discovered from embedded JSON files under `internal/i18n/locales/`:

1. Copy `internal/i18n/locales/en.json` to `internal/i18n/locales/<code>.json` (for example, `de.json`).
2. Update metadata (`code`, `name`, `native_name`, `order`, `plural_rule`), `format` rules (`decimal_sep`, `thousands_sep`, `min_grouping_digits`, `currency_code`, `currency_position`, `currency_space`, `percent_space`, `date_layout`, `datetime_layout`, `js_date_format`), and translate all entries in `messages`.
3. Rebuild or run `go test ./...` — `TestAllLocalesHaveCompleteKeys` automatically verifies key and format-placeholder parity, and the new language appears immediately in all language switchers and `Accept-Language` negotiation.

## Project Structure

```text
.
├── cmd/
│   └── quote-generator/    # Thin entrypoint (DB init, wiring, graceful shutdown)
├── internal/
│   ├── config/             # Environment variable loading and defaults
│   ├── i18n/               # Embedded JSON locale bundle, negotiation, and formatters
│   │   └── locales/        # Language definitions (pl.json, en.json, …)
│   ├── model/              # Domain structs, integer-grosze financial math, price/VAT parsing
│   ├── store/              # SQLite schema, migrations, and transactional queries
│   ├── importer/           # .xlsx/.xlsm workbook parser and Excel template generator
│   ├── exporter/           # Single-quote .xlsx workbook exporter (importer-compatible + formulas)
│   ├── pdf/                # Pure-Go A4 PDF renderer (Modern/Classic layouts + embedded Liberation Sans fonts)
│   └── server/             # HTTP routing, middleware, sessions, template funcs, handlers
├── web/
│   ├── embed.go            # //go:embed directives for templates, CSS, and favicon
│   ├── templates/          # Server-rendered Go HTML templates (and partials/)
│   └── static/             # Tailwind source (input.css), compiled CSS (app.css), SVG favicon
├── .github/                # CI, multi-arch GHCR release pipeline, Dependabot, templates
├── Dockerfile              # Multi-stage Alpine build (non-root runtime)
└── docker-compose.yml      # Ready-to-run Compose stack with persistent named volume
```

## Roadmap

- Configurable currency symbol and formatting

## Fonts & Third-Party Notices

Native PDF export embeds **Liberation Sans** (`Regular` and `Bold`) under the **SIL Open Font License 1.1** (`internal/pdf/fonts/OFL.txt`).

## Contributing

Contributions are welcome! Please read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) before opening an issue or pull request.

## Security

To report a vulnerability privately, please see [SECURITY.md](SECURITY.md).

## License

Copyright (C) 2026 Piotr Dzieniszewski

This program is free software; you can redistribute it and/or modify it under the terms of the **GNU General Public License** as published by the Free Software Foundation; either **version 2** of the License, or (at your option) any later version.

See the [LICENSE](LICENSE) file for the full text of the GNU General Public License v2.0.
