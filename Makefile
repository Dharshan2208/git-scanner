BINARY := git-scanner

.DEFAULT_GOAL := help
.PHONY: help build fmt vet test test-all bench lint clean

help: ## Show available Make targets
	@awk 'BEGIN {FS = ":.*## "; printf "Usage:\n  make <target>\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build the git-scanner binary
	go build -trimpath -o $(BINARY) .

fmt: ## Format Go source files with gofmt
	gofmt -w .

vet: ## Run go vet across all packages
	go vet ./...

test: ## Run offline tests with race detector (-short)
	go test -race -short ./...

test-all: ## Run all tests including external OSS repo checks
	go test -race ./...

bench: ## Run benchmarks in ./tests/
	go test -bench=. -benchmem -benchtime=3x ./tests/

lint: ## Run golangci-lint
	golangci-lint run ./...

clean: ## Remove build, coverage, temp, and report artifacts
	rm -f $(BINARY) coverage.out report.md report.json
	rm -rf temp/
