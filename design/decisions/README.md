# Architecture Decision Records (ADRs)

| ADR | Title | Status |
|-----|-------|--------|
| [001](001-sqlite-pure-go.md) | Pure-Go SQLite (`modernc.org/sqlite`) | Accepted (Retained in v2 for runtime state) |
| [002](002-obs-connection.md) | OBS WebSocket Connection Strategy | Superseded by [009](009-v2-clean-room-architecture.md) (Multi-instance supervisor) |
| [003](003-scenes-as-resources.md) | Scenes as MCP Resources | Evolved in [009](009-v2-clean-room-architecture.md) (`obs://{instance}/...`) |
| [004](004-tool-groups.md) | Tool Groups Configuration | Evolved in [009](009-v2-clean-room-architecture.md) (Live dynamic `AddTool`/`RemoveTools`) |
| [005](005-auth-storage.md) | Authentication Credential Storage | Superseded by [009](009-v2-clean-room-architecture.md) (OS Keyring + URL Elicitation) |
| [006](006-auto-detect-setup.md) | First-Run Setup Experience | Evolved in [009](009-v2-clean-room-architecture.md) (`huh/v2` wizard + `/setup`) |
| [007](007-web-ui-interfaces.md) | Web UI Interfaces | Superseded by [009](009-v2-clean-room-architecture.md) (Vite/React SPA + SSE) |
| [008](008-mcp-apps-port.md) | Initial MCP Apps Port (`mcpui-go`) | Superseded by [009](009-v2-clean-room-architecture.md) (Native `io.modelcontextprotocol/ui`) |
| [009](009-v2-clean-room-architecture.md) | **v2.0 Clean-Room Architecture, MCP 2026-07-28, & Hybrid Code Mode** | **Accepted** |
