# agentic-obs v2 Architecture

## System Overview

```mermaid
flowchart LR
    subgraph Clients["MCP & Human Clients"]
        Stdio["Claude Desktop / Cursor (stdio)"]
        HTTPClient["Remote / Streamable HTTP MCP Client"]
        Browser["Broadcast Control Room Browser"]
        Terminal["Charm v2 TUI / CLI"]
    end

    subgraph Binary["agentic-obs v2 Single Binary (Go 1.27)"]
        CLI["internal/cli (Cobra + Fang v2)"]
        MCP["internal/mcp (MCP 2026-07-28, go-sdk v1.9.1)"]
        CodeMode["internal/codemode (goja Pure-Go Sandbox)"]
        MCPApps["internal/mcpapps (io.modelcontextprotocol/ui)"]
        Web["internal/web (ServeMux + SSE + /mcp + /setup + Vite dist/)"]
        TUI["internal/tui (Bubble Tea v2 + Huh v2 + Glamour v2)"]
        Auto["internal/automation (EventBus + Cron)"]
        Shot["internal/screenshot (Binary BLOB Workers)"]
        OBS["internal/obs (Multi-Instance Manager + goobs v1.11)"]
        Store["internal/storage (SQLite WAL + Migrations)"]
        Cfg["internal/config (TOML + OS Keyring)"]
    end

    subgraph OBSNodes["OBS Studio Instances (v30–33+)"]
        OBS1["OBS 'default' (ws://127.0.0.1:4455)"]
        OBS2["OBS 'stream-pc' (ws://192.168.1.50:4455)"]
    end

    Stdio <--> MCP
    HTTPClient <--> Web --> MCP
    Browser <--> Web
    Terminal <--> TUI --> OBS
    CLI --> MCP & Web & TUI
    MCP --> CodeMode & MCPApps & OBS & Auto & Shot & Store
    CodeMode --> OBS & Auto & Store
    Web --> OBS & Auto & Store
    Auto --> OBS & Store
    Shot --> OBS & Store
    OBS <--> OBS1 & OBS2
    Cfg --> CLI & OBS & Web
```

## Key Architectural Pillars

1. **Single-Source Configuration & Secret Hygiene (`internal/config`)**
   - Declarative settings live in `os.UserConfigDir()/agentic-obs/config.toml` (`0600`).
   - OBS passwords live in the OS Keyring (`zalando/go-keyring`) and are stripped before writing TOML.
   - `AGENTIC_OBS_*` env vars override file settings cleanly for CI/containers.
2. **Multi-Instance OBS Core (`internal/obs`)**
   - `Manager` supervises 1..N `Controller` instances behind a single non-blocking `EventBus`.
   - Each `Client` runs a single supervisor goroutine with exponential backoff (1s → 30s) and race-free event forwarding.
   - `obs.Catalog()` reflects over `goobs.Categories` once to auto-index all ~140+ obs-websocket v5.7+ requests for `CallRaw` and `CallBatch`.
3. **Hybrid Tool Surface (`internal/mcp` + `internal/codemode`)**
   - **10 Curated Direct Tools** for common actions, typed schemas, MCP Apps UI bindings, and broadcast safety.
   - **2 Code Mode Tools (`obs_search`, `obs_execute`)** running an isolated pure-Go `dop251/goja` VM with timeout, call budget, `dry_run`, and the **same** destructive-action SEP-2322 confirmation policy as Direct Tools.
   - **2 Meta Tools (`obs_tool_groups`, `obs_help`)** supporting live runtime `AddTool`/`RemoveTools` mutations.
4. **Bleeding-Edge MCP `2026-07-28` Extensions**
   - **MCP Apps (`io.modelcontextprotocol/ui`)**: 4 Vite single-file HTML widgets using `@modelcontextprotocol/ext-apps/react`.
   - **Skills over MCP (`io.modelcontextprotocol/skills`)**: `skills/list` + `skill://<name>/SKILL.md`.
   - **Durable Tasks (`io.modelcontextprotocol/tasks`)**: SQLite-backed `tasks/get`, `tasks/list`, `tasks/cancel`.
   - **SEP-2322 Multi Round-Trip Requests**: Form confirmation for destructive actions and URL elicitation routing to local `/setup` for OBS passwords.
   - **Server Cards**: `GET /.well-known/mcp/server-card.json`.
5. **Embedded Frontend & Live TUI (`web/`, `internal/web`, `internal/tui`)**
   - Single-binary deployment via `//go:embed all:dist` (SPA + 4 MCP Apps bundles) and root `docs.go` (canonical Markdown docs + Agent Skills + SVG brand icons).
   - Real-time updates pushed over SSE (`/api/v1/events`) instead of polling.

See [ADR-009](decisions/009-v2-clean-room-architecture.md) for the complete rationale behind every v2 decision.
