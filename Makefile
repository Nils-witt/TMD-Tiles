# Build, test and lint tileserve-go. Run `make` or `make help` for the targets.
#
# frontend/embed.go embeds frontend/dist, so no Go command compiles without
# it. Every Go target creates an empty placeholder there if it's missing, as
# CI does, so Go-only work never needs Node. Run `make ui` (or `make ui build`)
# for a binary with the real UI.

BINARY  := bin/tileserve-go
PKG     := nilswitt.dev/tileserve-go

# Same build metadata as the Dockerfile and .goreleaser.yml set. VERSION stays
# empty unless HEAD is exactly a tag, matching an untagged release build.
VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS := -X $(PKG)/internal/version.Version=$(VERSION) -X $(PKG)/internal/version.Commit=$(COMMIT)

.DEFAULT_GOAL := help
.PHONY: help build run ui test test-race test-db lint fmt vulncheck check clean

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  %-10s %s\n", $$1, $$2}'

frontend/dist:
	mkdir -p frontend/dist && touch frontend/dist/.gitkeep

frontend/node_modules: frontend/package-lock.json
	npm --prefix frontend ci
	@touch $@

build: frontend/dist ## Build bin/tileserve-go (with whatever is in frontend/dist)
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/tileserve-go

run: frontend/dist ## Run the server; pass flags with ARGS="-jwt-secret ... -db-dsn ..."
	go run ./cmd/tileserve-go $(ARGS)

ui: frontend/node_modules ## Build the real SPA into frontend/dist
	npm --prefix frontend run build

test: frontend/dist ## Run the Go tests (store DB tests skip without TEST_DATABASE_URL)
	go test ./...

test-race: frontend/dist ## Run the Go tests with the race detector
	go test -race ./...

test-db: frontend/dist ## Run the store DB tests; TEST_DATABASE_URL must be a throwaway Postgres
	@test -n "$(TEST_DATABASE_URL)" || { echo "TEST_DATABASE_URL is not set: point it at a throwaway Postgres, these tests write data and never clean up" >&2; exit 1; }
	go test -race ./internal/store/

lint: frontend/dist ## Run golangci-lint
	golangci-lint run ./...

fmt: ## Format the Go code (gofumpt, via golangci-lint)
	golangci-lint fmt

vulncheck: frontend/dist ## Run govulncheck
	govulncheck ./...

check: lint vulncheck test ## Everything CI and the pre-commit hook run on Go code

clean: ## Remove build output
	rm -rf bin
