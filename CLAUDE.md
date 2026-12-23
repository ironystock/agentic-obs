# CLAUDE.md — agentic-obs v2 Developer Guide

This file provides authoritative architecture and coding guidance for contributors and coding agents working in `github.com/ironystock/agentic-obs/v2`.

## Stack & Toolchain

- **Go**: `1.27` (`toolchain go1.27.5`), module path `github.com/ironystock/agentic-obs/v2`, entry point `cmd/agentic-obs/main.go`.
- **MCP SDK**: `github.com/modelcontextprotocol/go-sdk v1.9.1` targeting **MCP `2026-07-28`** (`ServerCapabilities.AddExtension`, SEP-2322 Multi Round-Trip `InputRequests`, Streamable HTTP `/mcp`, `SetCacheable`, `AddReceivingCustomMethod`).
- **OBS Client**: `github.com/andreykaipov/goobs v1.11.1` (obs-websocket v5.7+, OBS 30–33 canvases, timeouts, `slog` logger adapter, reflection-indexed `obs.Catalog()`).
- **Code Mode Sandbox**: `github.com/dop251/goja` pure-Go JS runtime (`internal/codemode`) with timeout, call budget, `dry_run`, and unified destructive-action guard.
- **Storage**: `modernc.org/sqlite v1.64.0` (pure Go, runtime state only — WAL mode, `busy_timeout(5000)`, versioned migrations, binary `BLOB` screenshots, `mcp_tasks`).
- **Config & Secrets**: `github.com/pelletier/go-toml/v2` (`config.toml` in `os.UserConfigDir()/agentic-obs/`) + `github.com/zalando/go-keyring`.
- **CLI & TUI**: `github.com/spf13/cobra` + **Charm v2** (`charm.land/{fang,bubbletea,bubbles,lipgloss,glamour,huh}/v2`).
- **Frontend & MCP Apps**: `web/` (Vite 6 + React 19 + TypeScript + Tailwind v4 + `@modelcontextprotocol/ext-apps/react` v2.2.0 + `vite-plugin-singlefile`), compiled into `internal/web/dist/` and embedded via `//go:embed all:dist`.

## Repository Layout

```text
cmd/agentic-obs/       Minimal entry point calling internal/cli.Execute
docs.go                Root //go:embed for README.md, docs/*.md, skills/, design/*.svg
internal/
  automation/          Multi-instance EventBus + cron rule engine with cooldown & retention
  buildinfo/           Build version/commit/date injected via -ldflags
  cli/                 Cobra + Fang v2 commands (serve, tui, setup, doctor, config, version)
  codemode/            Searchable obs-websocket v5.7+ catalog + pure-Go goja JS sandbox
  config/              Unified TOML config, env overrides, OS keyring SecretStore, redaction
  docs/                Single-source markdown renderer (goldmark v1.8 + bluemonday + glamour v2)
  mcp/                 MCP 2026-07-28 server, hybrid tools, SEP-2322 elicitation, Skills, Tasks, Server Card
  mcpapps/             Native MCP Apps (io.modelcontextprotocol/ui) loader & metadata builders
  obs/                 Multi-instance Manager, single-goroutine supervisor, EventBus, raw/batch reflection dispatcher
  screenshot/          Multi-instance periodic binary-BLOB screenshot workers with adaptive backoff
  storage/             Runtime SQLite DB (presets, screenshots, action_history, automation, mcp_tasks)
  tui/                 Live Charm v2 Broadcast Control Room dashboard + huh/v2 setup wizard
  web/                 Go 1.22+ ServeMux HTTP server, REST/SSE, /mcp, Server Card, /setup, embedded dist/
web/                   Vite + React 19 + Tailwind v4 SPA & 4 single-file MCP Apps source
skills/                5 embedded Agent Skills served via io.modelcontextprotocol/skills
docs/                  Canonical user documentation (embedded directly into the binary)
design/                Architecture docs, roadmap, ADRs (see ADR-009 for v2 rebuild)
```

## Critical Invariants (Never Violate)

1. **Stdio Framing Purity**: NEVER use `fmt.Print*` anywhere in `internal/` (enforced by `.golangci.yml` `forbidigo`). All logging MUST go through `log/slog` writing strictly to `os.Stderr` or a configured log file. User-facing CLI commands write explicitly to `cmd.OutOrStdout()`.
2. **SEP-2322 Elicitation**: On MCP `2026-07-28`, NEVER call `req.Session.Elicit(...)` synchronously inside a tool handler. Always return `&mcpsdk.CallToolResult{InputRequests: ..., RequestState: ...}` via `ConfirmDestructive` / `CheckURLSetupElicitation` (which automatically works on both 2026-07-28 clients and legacy clients via `go-sdk`'s `serverMultiRoundTripMiddleware`).
3. **No Legacy `mcpui-go` or Charm v1**: All MCP Apps use native `io.modelcontextprotocol/ui` (`internal/mcpapps` + `@modelcontextprotocol/ext-apps/react`); all terminal UI uses `charm.land/*/v2`.
4. **Config vs. Runtime State Separation**: Declarative config lives in `config.toml`, secrets in OS Keyring (`go-keyring`), and runtime state (presets, binary BLOB screenshots, audit logs, automation rules, durable MCP tasks) in SQLite.
5. **Single-Source Docs & Skills**: Never copy markdown files into `internal/`; edit root `README.md`, `docs/*.md`, and `skills/*/SKILL.md` directly (embedded via root `docs.go`).

## Common Commands

```bash
# Rebuild Vite SPA + 4 single-file MCP Apps bundles
cd web && npm run typecheck && npm run build

# Verify & test all Go packages
go vet ./...
go test -cover ./...

# Build v2 binary
go build -o agentic-obs ./cmd/agentic-obs

# Smoke-test CLI
./agentic-obs version
./agentic-obs config show
./agentic-obs doctor --skip-obs
```
