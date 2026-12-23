# agentic-obs v2 Makefile
# Build automation for the MCP 2026-07-28 OBS Broadcast Controller

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "2.0.0-dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
DATE    ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

GOCMD   = go
GOBUILD = $(GOCMD) build
GOTEST  = $(GOCMD) test
GOVET   = $(GOCMD) vet
GOFMT   = gofmt
GOMOD   = $(GOCMD) mod

BINARY_NAME    = agentic-obs
BINARY_WINDOWS = $(BINARY_NAME).exe
CMD_PKG        = ./cmd/agentic-obs
BUILDINFO_PKG  = github.com/ironystock/agentic-obs/v2/internal/buildinfo

LDFLAGS = -ldflags "-s -w -X $(BUILDINFO_PKG).Version=$(VERSION) -X $(BUILDINFO_PKG).Commit=$(COMMIT) -X $(BUILDINFO_PKG).Date=$(DATE)"

.PHONY: all web build build-windows build-all test test-coverage test-race vet fmt fmt-check lint tidy verify clean run run-tui setup doctor install release release-snapshot ci check help

all: test build

web:
	cd web && npm ci && npm run typecheck && npm run build

build:
	$(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME) $(CMD_PKG)

build-windows:
	GOOS=windows GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_WINDOWS) $(CMD_PKG)

build-all:
	GOOS=linux GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-linux-amd64 $(CMD_PKG)
	GOOS=linux GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-linux-arm64 $(CMD_PKG)
	GOOS=darwin GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-darwin-amd64 $(CMD_PKG)
	GOOS=darwin GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-darwin-arm64 $(CMD_PKG)
	GOOS=windows GOARCH=amd64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_WINDOWS) $(CMD_PKG)
	GOOS=windows GOARCH=arm64 $(GOBUILD) $(LDFLAGS) -o $(BINARY_NAME)-windows-arm64.exe $(CMD_PKG)

test:
	$(GOTEST) -v -cover ./...

test-coverage:
	$(GOTEST) -v -coverprofile=coverage.out ./...
	$(GOCMD) tool cover -html=coverage.out -o coverage.html

test-race:
	CGO_ENABLED=1 $(GOTEST) -v -race ./...

vet:
	$(GOVET) ./...

fmt-check:
	@test -z "$$($(GOFMT) -l .)" || (echo "Files need formatting:" && $(GOFMT) -l . && exit 1)

fmt:
	$(GOFMT) -w .

lint: vet fmt-check

tidy:
	$(GOMOD) tidy

verify:
	$(GOMOD) verify

clean:
	rm -f $(BINARY_NAME) $(BINARY_WINDOWS) $(BINARY_NAME)-* coverage.out coverage.html
	rm -rf dist/

run: build
	./$(BINARY_NAME) serve

run-tui: build
	./$(BINARY_NAME) tui

setup: build
	./$(BINARY_NAME) setup

doctor: build
	./$(BINARY_NAME) doctor

install:
	$(GOCMD) install $(LDFLAGS) $(CMD_PKG)

release:
	goreleaser release --clean

release-snapshot:
	goreleaser release --snapshot --clean

ci: verify lint test build

check: fmt vet test

help:
	@echo "agentic-obs v2 Makefile targets:"
	@echo "  web              - Build Vite dashboard + 4 single-file MCP Apps"
	@echo "  build            - Build agentic-obs binary (./cmd/agentic-obs)"
	@echo "  test / test-race - Run unit & integration test suite"
	@echo "  lint / vet / fmt - Format and lint Go packages"
	@echo "  run / run-tui    - Run MCP server or live Charm v2 TUI"
	@echo "  setup / doctor   - Interactive onboarding wizard or diagnostics"
	@echo "  release-snapshot - Test GoReleaser v2 build locally"
