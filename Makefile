.PHONY: build test test-v test-integration clean install deps fmt lint coverage help check fmt-check vuln discipline-check

# Binary name
BINARY := rig

# Go parameters
GOCMD := go
GOBUILD := $(GOCMD) build
GOTEST := $(GOCMD) test
GOFMT := $(GOCMD) fmt
GOMOD := $(GOCMD) mod
GOVET := $(GOCMD) vet

# Build flags
LDFLAGS := -s -w

# The discipline plugin's gate checks, pinned to the plugin version this repository was set up with
DISCIPLINE_VERSION := 0.6.0
DISCIPLINE := uvx --from "git+https://github.com/chaordic-io/discipline@v$(DISCIPLINE_VERSION)\#subdirectory=plugins/discipline" discipline

# Default target
all: build

## build: Build the binary
build:
	$(GOBUILD) -ldflags "$(LDFLAGS)" -o $(BINARY) .

## build-debug: Build with debug symbols
build-debug:
	$(GOBUILD) -o $(BINARY) .

## test: Run tests
test:
	$(GOTEST) ./...

## test-v: Run tests with verbose output
test-v:
	$(GOTEST) -v ./...

## test-integration: Run integration tests (requires a running Docker or Podman engine)
test-integration:
	$(GOTEST) -tags integration -v ./...

## test-race: Run tests with race detector
test-race:
	$(GOTEST) -race ./...

## coverage: Run tests with coverage report
coverage:
	$(GOTEST) -coverprofile=coverage.out ./...
	$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

## fmt: Format code
fmt:
	$(GOFMT) ./...

## vet: Run go vet
vet:
	$(GOVET) ./...

## lint: Run golangci-lint
lint:
	@which golangci-lint > /dev/null || (echo "golangci-lint not installed. Run: mise install (version pinned in mise.toml)" && exit 1)
	golangci-lint run

## deps: Download dependencies
deps:
	$(GOMOD) download
	$(GOMOD) tidy

## clean: Remove build artifacts
clean:
	rm -f $(BINARY)
	rm -f coverage.out coverage.html

## install: Install to GOPATH/bin
install:
	$(GOCMD) install .

## uninstall: Remove from GOPATH/bin
uninstall:
	rm -f $(shell go env GOPATH)/bin/$(BINARY)

## run: Build and run with arguments (usage: make run ARGS="init")
run: build
	./$(BINARY) $(ARGS)

## docker-test: Test Docker connectivity
docker-test:
	@docker info > /dev/null 2>&1 && echo "Docker is running" || echo "Docker is not running"

## check: The gate: format, vet, lint, module checksums, unit (race) and integration tests, vulnerabilities, discipline
check: fmt-check vet lint
	$(GOMOD) verify
	$(GOTEST) -race ./...
	$(GOTEST) -tags integration ./...
	$(MAKE) vuln
	$(MAKE) discipline-check

## fmt-check: Fail if any Go file is not gofmt-formatted
fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

## vuln: Scan for known vulnerabilities reachable from the code
vuln:
	govulncheck ./...

## discipline-check: The discipline plugin's checks (review units, decisions, handover files)
discipline-check:
	$(DISCIPLINE) check

## help: Show this help message
help:
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed 's/^/ /'
