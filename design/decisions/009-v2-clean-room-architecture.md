# ADR-009: v2.0 Clean-Room Architecture, MCP 2026-07-28, and Hybrid Code Mode

- **Status**: Accepted
- **Date**: 2026-12-23
- **Supersedes**: Portions of ADR-002, ADR-005, ADR-007, ADR-008

## Context

By late 2026, `agentic-obs` v0.13.x carried substantial architectural debt:
- 81 flat MCP tools consuming excessive LLM context while still leaving ~70+ obs-websocket v5.7+ requests unreachable.
- Dependency on the deprecated `mcpui-go` (SEP-1865) library and Charm v1 (`github.com/charmbracelet/*`).
- Config split across 3 stores (Go structs, SQLite settings rows, and hardcoded defaults) with plaintext OBS passwords stored in SQLite.
- `fmt.Printf` calls inside `internal/obs` and `internal/automation` risking MCP stdio JSON-RPC corruption.
- Legacy server-rendered HTML templates polling REST endpoints every 3 seconds, duplicated markdown docs under `internal/docs/content/`, and a disconnected TUI.

Because backwards compatibility with v1 internals was explicitly not required, a clean-room v2.0 rebuild on branch `v2` (with `v0.13.0` tagged on `main`) delivers a cleaner, smaller, and far more capable architecture.

## Decisions

1. **Go 1.27 (`go1.27.5`) & Module `github.com/ironystock/agentic-obs/v2`**: Clean `cmd/agentic-obs` entry point, modern stdlib (`log/slog`, Go 1.22+ `ServeMux` routing, Go 1.25+ `http.NewCrossOriginProtection()`).
2. **Bleeding-Edge MCP `2026-07-28` (`go-sdk v1.9.1`)**:
   - Dual **stdio** and **Streamable HTTP (`/mcp`)** transports plus static `/.well-known/mcp/server-card.json`.
   - Native **MCP Apps (`io.modelcontextprotocol/ui`)** using `@modelcontextprotocol/ext-apps/react` v2.2.0 bundled via `vite-plugin-singlefile` — removing `mcpui-go` completely.
   - **Skills over MCP (`io.modelcontextprotocol/skills`, SEP-2640)** serving embedded `skills/` with SHA-256 manifests.
   - **Durable Tasks (`io.modelcontextprotocol/tasks`, SEP-2663)** backed by SQLite `mcp_tasks`.
   - **SEP-2322 Multi Round-Trip Form & URL Elicitation** replacing legacy server-initiated `elicitation/create` calls inside tool handlers.
3. **Hybrid Direct + Pure-Go Code Mode (`--tool-profile hybrid|code|direct`)**:
   - 10 curated domain tools + 2 Code Mode tools (`obs_search` + `obs_execute` running `dop251/goja` over ~140+ reflection-indexed `goobs v1.11.1` requests) + 2 meta tools (`obs_tool_groups`, `obs_help`) = 14 tools default with zero API gaps.
   - Unified destructive-action SEP-2322 confirmation policy enforced across both Direct Tools and Code Mode.
4. **Multi-Instance OBS Supervision**: `obs.Manager` supports 1..N OBS instances with zero-friction `"default"` fallback, single-goroutine backoff supervisor, shared `EventBus`, and OBS 30–33 canvases.
5. **Unified TOML Config + OS Keyring + Runtime-Only SQLite**: `config.toml` (`0600`) for settings, `zalando/go-keyring` for OBS passwords, SQLite WAL exclusively for runtime state (binary BLOB screenshots, presets, audit log, automation rules, durable tasks).
6. **Broadcast Control Room Web SPA & Charm v2 TUI**: Vite 6 + React 19 + Tailwind v4 SPA with live SSE (`/api/v1/events`); live `charm.land/{bubbletea,bubbles,lipgloss,glamour,huh,fang}/v2` CLI/TUI.

## Consequences

- **Positive**: ~80% reduction in default tool-schema token footprint with 100% obs-websocket v5.7+ API coverage; zero plaintext secrets in SQLite; zero stdout corruption (`forbidigo`-enforced); native MCP Apps & Skills discovery; true live TUI and real-time SSE dashboard.
- **Trade-off**: Intentional breaking change from v1 tool names (`get_obs_status` → `obs_status`, etc.) and config storage (`config.toml` + keyring instead of SQLite config rows). Users upgrading from v1 run `agentic-obs setup` once.
