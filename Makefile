SHELL := /bin/bash
.DEFAULT_GOAL := help

BIN ?= bin/ork
GO_FILES = git ls-files -z --cached --others --exclude-standard -- '*.go'

.PHONY: help setup check lint fmt fmt-check
.PHONY: build run test test-race smoke go-check go-lint go-fmt go-fmt-check
.PHONY: docs-install docs-dev docs-build docs-preview docs-check docs-lint docs-fmt docs-fmt-check

help: ## List contributor commands
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  make %-18s %s\n", $$1, $$2}' Makefile

setup: docs-install ## Install docs dependencies and download Go modules
	go mod download

check: go-check docs-check ## Check Go and the site without reformatting
lint: go-lint docs-lint ## Lint Go and the site
fmt: go-fmt docs-fmt ## Format Go and site sources in place
fmt-check: go-fmt-check docs-fmt-check ## Check formatting without rewriting files

build: ## Build bin/ork (override with BIN=path)
	go build -o "$(BIN)" ./cmd/ork

run: ## Run the CLI, e.g. make run ARGS="--help"
	go run ./cmd/ork $(ARGS)

test: ## Run Go tests (override with TEST_FLAGS="-run TestName")
	go test $(TEST_FLAGS) ./...

test-race: ## Run Go tests with the race detector
	go test -race $(TEST_FLAGS) ./...

smoke: ## Run the local script adapter smoke test
	./tests/script-smoke/smoke.sh

go-check: go-fmt-check go-lint test ## Check Go formatting, vet and test
go-lint: ## Run go vet
	go vet ./...

go-fmt: ## Format Go sources
	@set -o pipefail; $(GO_FILES) | xargs -0 gofmt -w

go-fmt-check: ## List unformatted Go files and fail if any are found
	@set -eo pipefail; files=$$($(GO_FILES) | xargs -0 gofmt -l); \
	if [[ -n "$$files" ]]; then \
		printf 'Run make go-fmt to format:\n%s\n' "$$files" >&2; exit 1; \
	fi

docs-install: ## Install locked site dependencies
	cd docs && npm ci

docs-dev: ## Start the Astro development server
	cd docs && npm run dev

docs-build: ## Build the site in docs/dist
	cd docs && npm run build

docs-preview: ## Preview the built site
	cd docs && npm run preview

docs-check: docs-lint docs-fmt-check docs-build ## Lint, check formatting and build the site
docs-lint: ## Run ESLint
	cd docs && npm run lint

docs-fmt: ## Format site sources with Prettier
	cd docs && npm run format

docs-fmt-check: ## Check site formatting with Prettier
	cd docs && npm run format:check
