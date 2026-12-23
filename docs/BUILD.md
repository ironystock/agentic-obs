# Building & Releasing

## Prerequisites

- **Go `1.27+`** (`toolchain go1.27.5` auto-managed by `go.mod`)
- **Node.js `22+` / `24+`** (only required when modifying the React SPA or MCP Apps under `web/`; pre-built assets are embedded in `internal/web/dist/`)
- Optional: `task` (Taskfile.yml), `golangci-lint` v2, `goreleaser` v2

## Build Commands

### 1. Build Frontend SPA + 4 Single-File MCP Apps

```bash
cd web
npm ci
npm run typecheck
npm run build
```

This compiles:
- `internal/web/dist/index.html` + `assets/*` (Broadcast Control Room SPA)
- `internal/web/dist/apps/{status-dashboard,scene-preview,audio-mixer,screenshot-gallery}.html` (self-contained single-file MCP Apps)

### 2. Build the Single Go Binary

```bash
go build -o agentic-obs ./cmd/agentic-obs
```

Or using `Taskfile.yml` / `Makefile`:

```bash
task build
# or
make build
```

## Testing & Quality Checks

```bash
# Unit & integration tests with coverage
go test -v -cover ./...

# Race detector (Linux/macOS or Windows with CGO/gcc)
CGO_ENABLED=1 go test -race ./...

# Static analysis & linting (enforces forbidigo stdio purity!)
go vet ./...
golangci-lint run ./...

# Docs & Skills verification
./scripts/verify-docs.sh
./scripts/verify-skills.sh
```

## Releasing (GoReleaser v2)

Tagging `vX.Y.Z` triggers `.github/workflows/release.yml`, which builds `web/`, compiles static `CGO_ENABLED=0` binaries for Linux, macOS, and Windows (`amd64` + `arm64`) with `-ldflags` targeting `internal/buildinfo`, packages `skills/` + checksums, and publishes the GitHub Release.

Test locally without publishing:

```bash
goreleaser release --snapshot --clean
```
