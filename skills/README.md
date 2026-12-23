# Agent Skills for agentic-obs v2

This directory contains 5 domain-specialist Agent Skills embedded directly inside the `agentic-obs` v2 binary and served over the **MCP Skills Extension (`io.modelcontextprotocol/skills`, SEP-2640)**.

## Automatic Discovery via MCP

In `agentic-obs` v2, MCP clients no longer need manual file copies to discover these skills:

1. Call `skills/list` to enumerate all 5 skills with SHA-256 content hashes and metadata.
2. Read `skill://<name>/SKILL.md` over `resources/read` to load the full domain workflow on demand.

You can still copy or symlink `skills/` into any local agent skills directory if desired.

## Available Skills (5)

| Skill | Focus | Primary v2 Tools |
|-------|-------|------------------|
| [`streaming-assistant`](streaming-assistant/SKILL.md) | Pre-stream flight checks, live broadcast management, replay highlights, virtual cam, automation macros | `obs_status`, `obs_scenes`, `obs_audio`, `obs_stream`, `obs_record`, `obs_output`, `obs_presets`, `obs_automation`, `obs_canvases` |
| [`scene-designer`](scene-designer/SKILL.md) | Visual layouts, text/image/browser overlays, transforms, cropping, filters, OBS 30–33 canvases | `obs_search`, `obs_execute`, `obs_scenes`, `obs_screenshots`, `obs_canvases` |
| [`audio-engineer`](audio-engineer/SKILL.md) | Pro-audio gain staging (dB), mute choreography, monitoring, audio filters | `obs_audio`, `obs_search`, `obs_execute`, `obs_status` |
| [`preset-manager`](preset-manager/SKILL.md) | Multi-instance scene visibility snapshots, diffing, preset application & naming hygiene | `obs_presets`, `obs_scenes`, `obs_screenshots` |
| [`studio-mode-operator`](studio-mode-operator/SKILL.md) | Preview/program broadcast directing, transition timing, safe rehearsal & emergency cuts | `obs_scenes`, `obs_output`, `obs_screenshots`, `obs_status` |

All tools accept an optional `instance` argument for multi-OBS setups (omitting `instance` targets the configured default OBS instance).
