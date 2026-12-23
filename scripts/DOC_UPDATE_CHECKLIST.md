# Documentation Update Checklist (agentic-obs v2)

Use this checklist whenever adding/changing MCP tools, extensions, CLI flags, HTTP APIs, or OBS capabilities.

## Checklist

1. **Canonical Docs (`docs/` & `README.md`)** — Single source embedded into the binary via `docs.go`:
   - [ ] Update [docs/TOOLS.md](../docs/TOOLS.md) if direct tools, tool profiles, or Code Mode helpers changed.
   - [ ] Update [docs/RESOURCES.md](../docs/RESOURCES.md) if `obs://` resources, MCP Apps, Skills, Tasks, or Prompts changed.
   - [ ] Update [docs/API.md](../docs/API.md) if `/api/v1/*`, `/mcp`, `/setup`, or Server Card endpoints changed.
   - [ ] Update [docs/QUICKSTART.md](../docs/QUICKSTART.md) or [docs/TROUBLESHOOTING.md](../docs/TROUBLESHOOTING.md) for CLI/config changes.
2. **Embedded Agent Skills (`skills/`)** — Served natively over `io.modelcontextprotocol/skills`:
   - [ ] Update affected `skills/<name>/SKILL.md` and `skills/README.md`.
3. **Examples & Architecture**:
   - [ ] Keep [examples/](../examples/README.md) (`config.multi-instance.toml`, `mcp-clients.json`, `code-mode-recipes.js`) valid against v2 schemas.
   - [ ] Add an ADR under `design/decisions/` for major architectural changes.
4. **Verify**:
   - [ ] `./scripts/verify-docs.sh`
   - [ ] `./scripts/verify-skills.sh`
   - [ ] `go test -count=1 ./internal/docs ./internal/mcp`
