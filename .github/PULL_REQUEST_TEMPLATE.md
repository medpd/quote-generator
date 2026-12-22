## Summary
Briefly describe the changes in this pull request and link any related issues.

## Checklist
- [ ] `make fmt` and `make vet` pass with no issues
- [ ] `make test` (`CGO_ENABLED=1 go test -race -count=1 ./...`) passes
- [ ] If Tailwind classes or `web/static/input.css` changed, `make css` was run and `web/static/app.css` is updated
- [ ] No real customer/company data, secrets, or `.env` files are included
- [ ] Documentation / `.env.example` updated if configuration or behavior changed
