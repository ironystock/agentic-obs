# agentic-obs v2

**AI Broadcast Controller for OBS Studio** — a clean-room v2.0 server built on **Go 1.27**, **MCP `2026-07-28`**, **`goobs v1.11` (obs-websocket v5.7+ / OBS 30–33+)**, **Hybrid Direct + Pure-Go Code Mode**, **embedded MCP Apps (`@modelcontextprotocol/ext-apps`)**, **Charm v2 TUI**, and a **Vite/React Broadcast Control Room**.

## Highlights

- **Bleeding-Edge MCP `2026-07-28` (`go-sdk v1.9.1`)**:
  - **Dual Transport**: `stdio` and **Streamable HTTP (`/mcp`)** (stateful or `--stateless`), plus static discovery at `/.well-known/mcp/server-card.json`.
  - **MCP Apps (`io.modelcontextprotocol/ui`)**: 4 self-contained single-file React 19 + Tailwind v4 widgets (`status-dashboard`, `scene-preview`, `audio-mixer`, `screenshot-gallery`) served as `text/html;profile=mcp-app` and bound via `_meta.ui.resourceUri` (zero deprecated `mcpui-go`).
  - **Skills over MCP (`io.modelcontextprotocol/skills`, SEP-2640)**: 5 embedded OBS workflow skills served natively via `skills/list` (with SHA-256 manifests) and `skill://<name>/SKILL.md` resources.
  - **Durable Tasks (`io.modelcontextprotocol/tasks`, SEP-2663)**: SQLite-backed long-running automation tasks (`tasks/get`, `tasks/list`, `tasks/cancel`).
  - **SEP-2322 Multi Round-Trip Form & URL Elicitation**: Destructive broadcast ops elicit confirmation across both Direct Tools and Code Mode; disconnected OBS credentials route to local `/setup` straight into the OS keyring (passwords never touch the LLM).
  - **Resource Subscriptions, Completions, Tool Annotations, Brand Icons, & Typed Output Schemas**.
- **Hybrid Tool Surface (`--tool-profile hybrid|code|direct`)**:
  - **14 tools** by default: 10 curated domain tools + 2 **Code Mode** tools (`obs_search` + `obs_execute` running a pure-Go `goja` sandbox over 100% of ~140+ auto-discovered obs-websocket v5.7+ requests) + 2 meta tools (`obs_tool_groups` with live `AddTool`/`RemoveTools`, `obs_help`).
- **Multi-Instance OBS Core**:
  - Zero-friction `"default"` instance; configure multiple OBS instances (dual-PC, vertical/horizontal, studio/backup) in `config.toml` and pass optional `instance` anywhere.
  - Single-goroutine exponential-backoff supervisor per instance, shared `EventBus`, and OBS 30–33 multi-canvas support.
- **Broadcast Control Room Web Dashboard & Live Charm v2 TUI**:
  - Embedded Vite/React/Tailwind v4 SPA with live **Server-Sent Events (`/api/v1/events`)**, interactive scene switcher with cached thumbnails, logarithmic dB audio mixer, automation panel, binary BLOB visual monitor, and embedded canonical docs.
  - Live **Charm v2** terminal dashboard (`agentic-obs tui`) and **`huh/v2`** interactive onboarding wizard (`agentic-obs setup`).
- **Clean Security & Ops**:
  - TOML config in `os.UserConfigDir()/agentic-obs/config.toml` (`0600`), OBS passwords in OS Keyring (`go-keyring`), SQLite WAL runtime state (`modernc.org/sqlite`), stdlib `http.NewCrossOriginProtection()`, optional Bearer token auth, and structured `log/slog` strictly to `stderr`.

## Quick Start

```bash
# 1. Interactive onboarding wizard (saves OBS password to OS Keyring)
agentic-obs setup

# 2. Verify config, keyring, SQLite, bundles, and OBS connectivity
agentic-obs doctor

# 3. Run MCP server (stdio + embedded web dashboard on http://127.0.0.1:8765)
agentic-obs serve

# Or run Streamable HTTP + stdio simultaneously
agentic-obs serve --transport both --tool-profile hybrid

# Or open the live Charm v2 terminal Broadcast Control Room
agentic-obs tui
```

### Claude Desktop / Cursor Configuration (stdio)

```json
{
  "mcpServers": {
    "agentic-obs": {
      "command": "agentic-obs",
      "args": ["serve"]
    }
  }
}
```

### Streamable HTTP MCP Endpoint

- Endpoint: `http://127.0.0.1:8765/mcp`
- Discovery Server Card: `http://127.0.0.1:8765/.well-known/mcp/server-card.json`
- Web Dashboard: `http://127.0.0.1:8765/`

## Documentation

All documentation below is also embedded directly into the `agentic-obs` binary (readable in the Web Dashboard and `agentic-obs tui` Docs tab):

- [Quick Start Guide](docs/QUICKSTART.md)
- [Hybrid Tools & Code Mode Reference](docs/TOOLS.md)
- [Resources, MCP Apps, Skills & Tasks](docs/RESOURCES.md)
- [HTTP REST, SSE & Streamable HTTP API](docs/API.md)
- [Visual Monitoring & Screenshots](docs/SCREENSHOTS.md)
- [Building & Releasing](docs/BUILD.md)
- [Troubleshooting & Diagnostics](docs/TROUBLESHOOTING.md)
- [Architecture Overview](design/ARCHITECTURE.md)
- [Agent Skills](skills/README.md)

## License

MIT — see [LICENSE](LICENSE).
