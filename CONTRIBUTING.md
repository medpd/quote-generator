# Contributing to Generator Ofert (`quote-generator`)

Thank you for considering contributing! Below are the guidelines to help keep contributions smooth and maintainable.

## Getting Started

1. Fork the repository and create a feature branch from `main`:
   ```bash
   git checkout -b feat/my-change
   ```
2. Make sure you have Go 1.23+ and a C compiler (`gcc` or `clang`) installed for SQLite CGO builds.
3. Run the existing test suite to verify your local environment:
   ```bash
   make test
   ```

## Development Guidelines

- **Formatting & Linting**: Run `make lint` (`gofmt`, `go vet`, and optionally `golangci-lint`) before pushing.
- **Tests**: Add or update unit/handler tests for new features and bug fixes. Ensure `CGO_ENABLED=1 go test -race -count=1 ./...` passes with zero warnings or races.
- **Tailwind CSS**: Whenever you add or change Tailwind utility classes in `*.html` or `static/input.css`, regenerate the embedded stylesheet with:
  ```bash
  make css
  ```
  Commit the updated `static/app.css` alongside your template changes.
- **No Real Client Data**: Never commit real customer names, invoices, spreadsheets, or `.env` files. Use synthetic, anonymized fixtures in tests.
- **Database Migrations**: Schema changes in `store_schema.go` must remain backward-compatible and idempotent on existing SQLite databases.
- **Financial Arithmetic**: Keep monetary calculations in integer minor units (*grosze* in `models.go`) to avoid floating-point rounding drift.

## Pull Request Process

1. Keep pull requests focused on a single feature or fix.
2. Fill out the pull request template clearly describing what changed and how it was verified.
3. Ensure all CI checks pass.

## License

By contributing to this project, you agree that your contributions will be licensed under the same license as the project (GNU GPL v2.0 or later — see [LICENSE](LICENSE)).
