# AGENTS.md — Coding Agent Instructions for agentic-obs v2

See [CLAUDE.md](CLAUDE.md) for the full architecture, package layout, and developer guide.

## Non-Negotiable Invariants

1. **MCP Stdio Framing Purity**: Never call `fmt.Print*` anywhere under `internal/`. All runtime logging goes via `log/slog` to `os.Stderr` (or `log.file`); CLI user output writes explicitly to `cmd.OutOrStdout()`. Enforced by `.golangci.yml` (`forbidigo`) and `.github/workflows/ci.yml`.
2. **MCP `2026-07-28` SEP-2322 Elicitation**: Never call `req.Session.Elicit(...)` synchronously inside tool handlers. Return `&mcpsdk.CallToolResult{InputRequests: ..., RequestState: ...}` via `ConfirmDestructive` or `CheckURLSetupElicitation`.
3. **No Legacy v1 Stack**: Do not reintroduce `mcpui-go` or Charm v1 (`github.com/charmbracelet/{bubbletea,bubbles,lipgloss,glamour,huh,fang}`). Use native `internal/mcpapps` (`io.modelcontextprotocol/ui`) and `charm.land/*/v2`.
4. **Config vs. Runtime State**: Declarative config lives in `config.toml` (`internal/config`), OBS passwords in OS Keyring (`zalando/go-keyring`), and runtime state (binary BLOB screenshots, presets, audit logs, automation rules, durable `mcp_tasks`) in SQLite (`internal/storage`).
5. **Single-Source Docs & Skills**: Edit canonical root `README.md`, `docs/*.md`, and `skills/*/SKILL.md` directly (embedded via root `docs.go`).
6. **Embedded Web Dist**: After modifying `web/`, run `cd web && npm run typecheck && npm run build` so `internal/web/dist/` stays synchronized.

## Verification Commands

```bash
cd web && npm run typecheck && npm run build
go vet ./...
go test -count=1 -cover ./...
./scripts/verify-docs.sh
./scripts/verify-skills.sh
```
