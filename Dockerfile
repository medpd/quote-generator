# syntax=docker/dockerfile:1

# Build stage
FROM golang:1.27-alpine AS builder

WORKDIR /app

# Install C toolchain required by CGO / mattn/go-sqlite3
RUN apk add --no-cache gcc musl-dev

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

# Templates, CSS, and favicon are embedded via //go:embed into the single binary
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 go build -trimpath -o quote-generator -ldflags="-s -w -X main.version=${VERSION}" ./cmd/quote-generator

# Minimal runtime stage
FROM alpine:3.25

LABEL org.opencontainers.image.title="Generator Ofert (quote-generator)" \
      org.opencontainers.image.description="Self-hosted B2B sales quote generator with versioning, Excel import, and print layouts" \
      org.opencontainers.image.source="https://github.com/medpd/quote-generator" \
      org.opencontainers.image.licenses="GPL-2.0-or-later"

# tzdata enables TZ / Europe/Warsaw timestamps; ca-certificates supports TLS if needed
RUN apk add --no-cache tzdata ca-certificates

# Create a dedicated non-root user and persistent data directory
RUN addgroup -S -g 1000 app \
    && adduser -S -u 1000 -G app app \
    && mkdir -p /app /data \
    && chown -R app:app /app /data

WORKDIR /app

COPY --from=builder --chown=app:app /app/quote-generator .

USER app

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://localhost:8080/health || exit 1

CMD ["./quote-generator"]
