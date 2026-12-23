# Changelog

All notable changes to `agentic-obs` are documented in this file.

## [2.0.0] - 2026-12-23

Complete clean-room v2.0 architectural revamp (breaking release; v1 archived at tag `v0.13.0`).

### Added
- **Go 1.27 (`go1.27.5`) & Module `v2`**: Rebuilt cleanly under `github.com/ironystock/agentic-obs/v2` and `cmd/agentic-obs/`.
- **MCP `2026-07-28` (`go-sdk v1.9.1`)**:
  - Dual **stdio** and **Streamable HTTP (`/mcp`)** transports (stateful and `--stateless`), plus static pre-connection discovery at `/.well-known/mcp/server-card.json`.
  - **MCP Apps (`io.modelcontextprotocol/ui`)**: Replaced deprecated `mcpui-go` with 4 embedded Vite + React 19 + `@modelcontextprotocol/ext-apps/react` v2.2.0 single-file HTML bundles (`status-dashboard`, `scene-preview`, `audio-mixer`, `screenshot-gallery`).
  - **Skills over MCP (`io.modelcontextprotocol/skills`, SEP-2640)**: Native `skills/list` with SHA-256 manifests and `skill://<name>/SKILL.md` resources for all 5 embedded OBS Agent Skills.
  - **Durable Tasks (`io.modelcontextprotocol/tasks`, SEP-2663)**: SQLite-backed `tasks/get`, `tasks/list`, `tasks/cancel` for async automation rule executions.
  - **SEP-2322 Multi Round-Trip Form & URL Elicitation**: Destructive broadcast controls & Code Mode mutations elicit confirmation; disconnected OBS credentials route to local `/setup` writing straight into OS Keyring.
  - Resource subscriptions (`obs://{instance}/...`), argument completions with `CompleteContext`, Tool Annotations, Brand Icons, and strict typed `OutputSchema`s.
- **Hybrid Direct + Pure-Go Code Mode Tool Surface (`--tool-profile hybrid|code|direct`)**:
  - 10 curated domain tools + `obs_search` & `obs_execute` (`dop251/goja` pure-Go sandbox covering 100% of ~140+ auto-discovered `goobs v1.11.1` obs-websocket v5.7+ requests) + `obs_tool_groups` (real dynamic `AddTool`/`RemoveTools`) & `obs_help`.
- **Multi-Instance OBS Core (`internal/obs`)**:
  - Multi-instance `obs.Manager` with zero-friction `"default"` instance, single-goroutine exponential-backoff reconnect supervisor, shared `EventBus`, `slog` adapter, and OBS 30–33 multi-canvas support.
- **Broadcast Control Room Web Dashboard (`web/` + `internal/web`)**:
  - Vite 6 + React 19 + TypeScript + Tailwind v4 SPA replacing legacy Go `html/template` polling with live **SSE (`/api/v1/events`)**, versioned `/api/v1/*` REST APIs, cached scene thumbnails, stdlib `http.NewCrossOriginProtection()`, and optional Bearer auth.
- **Live Charm v2 TUI & Cobra/Fang v2 CLI (`internal/tui`, `internal/cli`)**:
  - Live `bubbletea/v2` + `bubbles/v2` + `lipgloss/v2` + `glamour/v2` dashboard connected directly to OBS, `huh/v2` interactive `setup` wizard, `doctor` diagnostics, `config` subcommands, and `fang/v2` CLI styling.
- **Unified TOML Config + OS Keyring + Binary BLOB SQLite**:
  - Single canonical `config.toml`, `zalando/go-keyring` secret store, runtime-only `modernc.org/sqlite v1.64.0` storing raw binary screenshot BLOBs and versioned migrations.
- **Modern Tooling & CI/CD**: `.golangci.yml` v2 (with `forbidigo` enforcing stdio purity), `Taskfile.yml`, GoReleaser v2 (zero deprecations), 3-OS GitHub Actions CI + `govulncheck` + automated release workflow.

### Removed
- Removed deprecated `github.com/ironystock/mcpui-go` (SEP-1865).
- Removed Charm v1 (`github.com/charmbracelet/*`) dependencies.
- Removed duplicated `internal/docs/content/` copies (replaced by root `docs.go` single-source embed).
- Removed legacy v1 81-tool surface and `config/` flat package in favor of v2 Hybrid + Code Mode and unified `internal/config`.

---

For v0.1.0–v0.13.0 history, see git tag [`v0.13.0`](https://github.com/ironystock/agentic-obs/releases/tag/v0.13.0).
