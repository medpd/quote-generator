# Generator Ofert (`quote-generator`)

A lightweight, self-hosted web application for creating, versioning, managing, and printing B2B sales quotes. Built with Go, SQLite, and embedded Tailwind CSS as a single standalone binary or minimal Alpine Docker image.

> **Language note:** The web interface, validation messages, print templates, and CSV headers are currently in **Polish** (`PLN` currency, `NIP` tax ID, default `23%` VAT). Multi-language (i18n) and configurable currency support are planned on the roadmap.

## Features

- **Quote Draft Editor**
  - Net and gross unit price entry with automatic conversion, Polish currency/number input tolerance (spaces, `zł`, `PLN`, comma/dot decimals), and exact integer *grosze* arithmetic (eliminating `0.01` rounding discrepancies).
  - Per-item quantity, percentage markup (`marża`), warranty (`gwarancja`), and notes.
  - Configurable default VAT rate in user settings plus per-quote VAT override (`0%–100%`).
  - Drag-and-drop line-item reordering and per-user activity log.
- **Quote Lifecycle & Versioning**
  - Automatic unique quote numbers (`YYYYMMDD-<userID>-<random>`).
  - Status workflow: **Active** (`active`), **Won** (`won`), and **Archived** (`archived` — protected against accidental edits).
  - Automatic version history (`v1`, `v2`, …) when saving changes under the same quote name, with full version browsing and historical print rendering.
  - One-click quote duplication and full CSV export (with spreadsheet formula-injection sanitization).
- **Excel (`.xlsx` / `.xlsm`) Import**
  - Downloadable ready-to-use `.xlsx` template (`/import/template.xlsx`).
  - Multi-sheet upload preview supporting both simple tabular sheets and multi-row *Kalkulator* margin spreadsheets, with append or replace-draft modes and ZIP-bomb protection.
- **Two Printable Layouts**
  - **Classic** (`/print-quote`) and **Modern Editorial** (`/print-quote-alt`) layouts with interactive print/validity date pickers and clean `@media print` pagination.
- **Multi-User & Admin Panel**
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
- Node.js / `npx` *(only required if modifying Tailwind classes in HTML templates or `static/input.css`)*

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
| `LOG_LEVEL` | `info` | JSON log level: `debug`, `info`, `warn`, or `error`. |
| `DEFAULT_ADMIN_EMAIL` | `admin@example.com` | Email for the initial admin user (seeded only when no admin exists). |
| `DEFAULT_ADMIN_PASSWORD` | *(generated once)* | Password for the initial admin user. If unset, a random password is generated and logged once on first startup. |
| `DEFAULT_COMPANY_NAME` | `""` | Optional default company name seeded for newly created users. |
| `DEFAULT_COMPANY_ADDRESS` | `""` | Optional default company address seeded for newly created users. |
| `DEFAULT_COMPANY_EMAIL` | `""` | Optional default company email seeded for newly created users. |

## Project Structure

```text
.
├── main.go                 # Entrypoint, SQLite setup, //go:embed templates, graceful shutdown
├── routes.go               # HTTP routing and middleware wiring
├── middleware.go           # Security headers, CSRF same-origin check, auth rate limiter, session guards
├── models.go               # Domain structs and exact integer-grosze financial calculations
├── helpers.go              # Price/VAT parsing, embedded CSS/favicon handlers, session store
├── template_funcs.go       # Custom html/template helpers
├── excel_import.go         # .xlsx/.xlsm workbook parser and template generator
├── handlers_*.go           # HTTP handlers (auth, records/draft, quotes, import, settings, admin)
├── store_*.go              # SQLite schema, migrations, and transactional queries
├── *.html                  # Server-rendered Go HTML templates (embedded at compile time)
├── static/                 # Tailwind source (input.css), compiled CSS (app.css), SVG favicon
├── Dockerfile              # Multi-stage Alpine build (non-root runtime)
└── docker-compose.yml      # Ready-to-run Compose stack with persistent named volume
```

## Roadmap

- Internationalization (i18n) with English and Polish UI locales
- Configurable currency symbol and formatting
- Native server-side PDF export option
- Client directory / saved customer profiles

## Contributing

Contributions are welcome! Please read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) before opening an issue or pull request.

## Security

To report a vulnerability privately, please see [SECURITY.md](SECURITY.md).

## License

Copyright (C) 2026 Piotr Dzieniszewski

This program is free software; you can redistribute it and/or modify it under the terms of the **GNU General Public License** as published by the Free Software Foundation; either **version 2** of the License, or (at your option) any later version.

See the [LICENSE](LICENSE) file for the full text of the GNU General Public License v2.0.
