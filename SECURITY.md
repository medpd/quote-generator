# Security Policy

## Supported Versions

Security fixes are applied to the latest `main` branch and the most recent minor release.

| Version | Supported |
| --- | --- |
| `1.x` | Yes |
| `< 1.0` | No |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues.**

Instead, please report them privately using **GitHub Security Advisories** (`Security` → `Advisories` → `Report a vulnerability` on this repository).

Please include:

- A description of the vulnerability and its potential impact
- Steps to reproduce or a minimal proof of concept
- Any suggested fix or mitigation (optional)

You can expect an initial acknowledgment within 7 days. Once confirmed, we will work on a fix and coordinate disclosure.

## Production Deployment Checklist

When self-hosting `quote-generator` in production:

- Always set a strong, unique `SESSION_KEY` (at least 32 random bytes, e.g. `openssl rand -hex 32`).
- Serve behind HTTPS and set `COOKIE_SECURE=true`.
- Immediately change the generated initial admin password after first login (or supply a strong `DEFAULT_ADMIN_PASSWORD` on first boot).
- Disable open registration in **Panel administracyjny → Użytkownicy** once your team accounts are created.
- Keep your SQLite database volume backed up and restrict host access to the database file.
