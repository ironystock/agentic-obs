# agentic-obs v2 Project Plan

`agentic-obs` v2.0 is a clean-room architectural rebuild of the OBS Studio MCP server (v1 archived at tag `v0.13.0`).

## Completed v2.0 Architecture Milestones

1. **Core Platform & Security Foundation**
   - Go `1.27` (`toolchain go1.27.5`), module `github.com/ironystock/agentic-obs/v2`, `cmd/agentic-obs` entrypoint.
   - Unified TOML configuration (`internal/config`) + OS Keyring (`zalando/go-keyring`) + env overrides + redaction.
   - Pure-Go runtime SQLite (`modernc.org/sqlite v1.64.0`) with WAL mode, `busy_timeout`, versioned migrations, multi-instance columns, raw binary BLOB screenshots, and `mcp_tasks`.
2. **Multi-Instance OBS Supervision & Automation**
   - `obs.Manager` supervising 1..N OBS Studio instances (v30–33+, `goobs v1.11.1`) behind a single `EventBus` with single-goroutine exponential backoff and OBS multi-canvas support.
   - Reflection-indexed `obs.Catalog()` + `CallRaw` / `CallBatch` covering ~140+ obs-websocket v5.7+ requests.
   - Race-free `automation.Engine` (EventBus + cron, dispatch-time cooldowns, `OnError=stop`, cancellable delays, retention sweep) and `screenshot.Manager` (binary BLOBs, adaptive error backoff).
3. **Bleeding-Edge MCP `2026-07-28` & Hybrid Code Mode**
   - Official `go-sdk v1.9.1`: stdio + Streamable HTTP (`/mcp`, stateful/stateless), `/.well-known/mcp/server-card.json`.
   - 14 hybrid tools (10 curated direct + `obs_search`/`obs_execute` pure-Go `goja` sandbox + `obs_tool_groups`/`obs_help`), switchable via `--tool-profile hybrid|code|direct`.
   - Native **MCP Apps (`io.modelcontextprotocol/ui`)**, **Skills over MCP (`io.modelcontextprotocol/skills`)**, **Durable Tasks (`io.modelcontextprotocol/tasks`)**, and **SEP-2322 Multi Round-Trip Form & URL Elicitation**.
4. **Broadcast Control Room Web Dashboard & Live Charm v2 TUI**
   - Vite 6 + React 19 + TypeScript + Tailwind v4 + `@modelcontextprotocol/ext-apps/react` v2.2.0 SPA & 4 single-file MCP Apps bundles embedded into `internal/web/dist/`.
   - Go 1.22+ `ServeMux` with live SSE `/api/v1/events`, `/setup` keyring onboarding, `http.NewCrossOriginProtection()`, and optional Bearer auth.
   - Live Charm v2 TUI (`bubbletea/v2`, `bubbles/v2`, `lipgloss/v2`, `glamour/v2`), `huh/v2` setup wizard, and Cobra + `fang/v2` CLI (`serve`, `tui`, `setup`, `doctor`, `config`, `version`).
5. **Quality, Docs, & Release Automation**
   - Single-source embedded docs (`docs.go` + `internal/docs`) and embedded Agent Skills (`skills/`).
   - `.golangci.yml` v2 (`forbidigo` enforcing stdio purity), `Taskfile.yml`, `Makefile`, GoReleaser v2, 3-OS GitHub Actions CI + `govulncheck` + automated release workflow.
