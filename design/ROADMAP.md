# agentic-obs Roadmap

## Released: v2.0 — Clean-Room Modern Rebuild

- [x] Go 1.27 (`go1.27.5`), module `v2`, `cmd/agentic-obs` + Cobra/Fang v2 CLI
- [x] Unified `config.toml` + OS Keyring (`go-keyring`) + runtime-only SQLite WAL (`modernc.org/sqlite v1.64.0`)
- [x] Multi-instance OBS core (`goobs v1.11.1`, single-goroutine supervisor, `EventBus`, OBS 30–33 canvases)
- [x] MCP `2026-07-28` (`go-sdk v1.9.1`): stdio + Streamable HTTP (`/mcp`), Server Cards, SEP-2322 Form/URL Elicitation, Resource Subscriptions, Completions, Icons, Annotations
- [x] Hybrid Direct + Pure-Go Code Mode (`obs_search` + `obs_execute` over `dop251/goja`)
- [x] Native MCP Apps (`io.modelcontextprotocol/ui`, Vite + React 19 + `@modelcontextprotocol/ext-apps/react` v2.2.0) — deprecated `mcpui-go` removed
- [x] Skills over MCP (`io.modelcontextprotocol/skills`) & Durable Tasks (`io.modelcontextprotocol/tasks`)
- [x] Embedded Broadcast Control Room SPA with live SSE (`/api/v1/events`) & secure `/setup`
- [x] Live Charm v2 TUI (`bubbletea/v2`, `bubbles/v2`, `lipgloss/v2`, `glamour/v2`, `huh/v2`)

## Planned Post-v2.0 Enhancements

- **v2.1 — OAuth 2.1 / Protected Resource Metadata** (`/.well-known/oauth-protected-resource`) for remote multi-operator Studio deployments over HTTPS.
- **v2.2 — Audio Metering Stream**: Optional opt-in `InputVolumeMeters` high-frequency VU telemetry over SSE and the Audio Mixer MCP App.
- **v2.3 — Visual Automation Rule Builder**: Interactive drag-and-drop rule editor in the Broadcast Control Room SPA and preset diff viewer.
- **v2.4 — Package Managers**: Homebrew formula (`brew install ironystock/tap/agentic-obs`), Winget manifest, and OCI container image for headless remote studio servers.
