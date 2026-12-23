APP_NAME := quote-generator
IMAGE_NAME := ghcr.io/medpd/quote-generator
IMAGE_TAG ?= dev
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
DOCKER_BIN := docker

.PHONY: all build run css lint fmt vet test cover docker docker-run clean help

all: lint test build

css:
	npx -y tailwindcss@3 -i web/static/input.css -o web/static/app.css --minify

build:
	CGO_ENABLED=1 go build -trimpath -o $(APP_NAME) -ldflags="-s -w -X main.version=$(VERSION)" ./cmd/quote-generator

run: build
	DB_PATH="$${DB_PATH:-./data.db}" ./$(APP_NAME)

lint: fmt vet
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	else \
		echo "golangci-lint not installed, skipping (install: https://golangci-lint.run/usage/install/)"; \
	fi

fmt:
	@test -z "$$(gofmt -l .)" || { echo "Files not formatted:"; gofmt -l .; exit 1; }

vet:
	go vet ./...

test:
	CGO_ENABLED=1 go test -race -count=1 ./...

cover:
	CGO_ENABLED=1 go test -race -coverprofile=cover.out ./...
	go tool cover -func=cover.out | tail -n 1

docker:
	$(DOCKER_BIN) build -t $(IMAGE_NAME):$(IMAGE_TAG) .

docker-run: docker
	$(DOCKER_BIN) run --rm -p 8080:8080 $(IMAGE_NAME):$(IMAGE_TAG)

clean:
	rm -f $(APP_NAME)
	rm -f *.tar
	rm -f cover.out

help:
	@echo "Available targets:"
	@echo "  all         - Run lint, test, and build"
	@echo "  build       - Compile the Go binary"
	@echo "  run         - Build and run locally (uses ./data.db)"
	@echo "  css         - Rebuild minified Tailwind CSS (web/static/app.css)"
	@echo "  lint        - Run gofmt, go vet, and golangci-lint (if installed)"
	@echo "  fmt         - Check formatting with gofmt"
	@echo "  vet         - Run go vet"
	@echo "  test        - Run tests with race detector"
	@echo "  cover       - Run tests and print statement coverage"
	@echo "  docker      - Build Docker image (IMAGE_TAG=xxx)"
	@echo "  docker-run  - Build and run Docker container"
	@echo "  clean       - Remove build, tarball, and coverage artifacts"
