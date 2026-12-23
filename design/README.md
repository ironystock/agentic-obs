# Design Documentation (agentic-obs v2)

Architecture documents, UX specification, roadmap, and Architecture Decision Records (ADRs) for `agentic-obs` v2.

> Historical v0.x sprint logs and FB-20 prompt audits are archived in git tag [`v0.13.0`](https://github.com/ironystock/agentic-obs/tree/v0.13.0/design).

## Contents

| Document | Description |
|----------|-------------|
| [ARCHITECTURE.md](ARCHITECTURE.md) | System diagram, multi-instance OBS core, MCP `2026-07-28` extensions, Hybrid + Code Mode design |
| [UX-SPEC.md](UX-SPEC.md) | Broadcast Control Room v2.0 visual tokens & interaction spec across Web SPA, MCP Apps, and Charm v2 TUI |
| [ROADMAP.md](ROADMAP.md) | Completed v2.0 milestones and planned v2.x enhancements |
| [decisions/](decisions/README.md) | Architecture Decision Records (ADRs 001–009; see [ADR-009](decisions/009-v2-clean-room-architecture.md) for the v2 rebuild) |
| [Logo](logo.svg) · [Icon](favicon.svg) · [Banner](brand/tally/banner.jpg) | Tally artwork for the dashboard, browser tabs, MCP clients and README |
| [Font licenses](brand/fonts/LICENSE.txt) | Licenses for the local fonts bundled with the dashboard and MCP Apps |

## v2.0 Surface Summary

**14 Default Hybrid Tools** (covering **147 obs-websocket v5.7+ requests** via Code Mode) · **4 MCP Apps (`io.modelcontextprotocol/ui`)** · **5 Embedded Agent Skills (`io.modelcontextprotocol/skills`)** · **4 `obs://` Resource Templates** · **10 Workflow Prompts**

## Related Documents

- [README.md](../README.md) — Project overview & quick start
- [CLAUDE.md](../CLAUDE.md) & [AGENTS.md](../AGENTS.md) — Contributor & coding-agent guides
- [CHANGELOG.md](../CHANGELOG.md) — Release history
- [docs/README.md](../docs/README.md) — Canonical embedded user documentation
