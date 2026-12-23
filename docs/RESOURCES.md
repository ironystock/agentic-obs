# Resources, MCP Apps, Skills, Tasks & Prompts

`agentic-obs` v2 implements **MCP `2026-07-28`** and the official `io.modelcontextprotocol/*` extensions.

## OBS Resources & Subscriptions

All OBS domain resources use multi-instance `obs://` URI templates with live `resources/subscribe` updates bridged from the OBS `EventBus`:

| URI Template | MIME Type | Description |
|--------------|-----------|-------------|
| `obs://{instance}/scene/{name}` | `application/json` | Live scene items, visibility, transforms, and source types |
| `obs://{instance}/preset/{name}` | `application/json` | Saved scene visibility preset definition |
| `obs://{instance}/screenshot/{name}` | `image/*` | Latest captured binary screenshot frame |
| `obs://{instance}/canvas/{uuid}` | `application/json` | OBS 30–33 canvas metadata |

Argument completions (`completion/complete` with `CompleteContext`) dynamically suggest configured OBS instances, live scenes, presets, and screenshot sources.

## MCP Apps (`io.modelcontextprotocol/ui`)

Replaced the deprecated `mcpui-go` library with 4 self-contained Vite + React 19 + Tailwind v4 + `@modelcontextprotocol/ext-apps/react` single-file bundles served as `text/html;profile=mcp-app`:

| UI Resource URI | Bound Tool (`_meta.ui.resourceUri`) | Interactive Capabilities |
|-----------------|-------------------------------------|--------------------------|
| `ui://agentic-obs/status-dashboard` | `obs_status` | Live tally badges, FPS/CPU/RAM telemetry, multi-instance health |
| `ui://agentic-obs/scene-preview` | `obs_scenes` | Click-to-cut scene grid, Studio Mode Preview staging & transition |
| `ui://agentic-obs/audio-mixer` | `obs_audio` | Logarithmic dB faders and instant mute controls |
| `ui://agentic-obs/screenshot-gallery` | `obs_screenshots` | Visual monitor snapshots and capture cadence view |

## Skills over MCP (`io.modelcontextprotocol/skills`, SEP-2640)

- **`skills/list`**: Returns all 5 embedded Agent Skills (`streaming-assistant`, `scene-designer`, `audio-engineer`, `preset-manager`, `studio-mode-operator`) with file lists and SHA-256 hashes.
- **`skill://{name}/SKILL.md`**: Standard MCP resource returning the full skill markdown.

## Durable Tasks (`io.modelcontextprotocol/tasks`, SEP-2663)

Triggering an automation rule with `async: true` (or any rule containing a `delay` step) executes asynchronously as a durable SQLite-backed task:

- **`tasks/get`** (`{"taskId": "..."}`) — Inspect status (`working`, `completed`, `failed`, `cancelled`), progress, step message, and final result.
- **`tasks/list`** — List recent tasks with optional status filter.
- **`tasks/cancel`** (`{"taskId": "..."}`) — Cancel an in-flight automation task immediately.

## SEP-2322 Multi Round-Trip Elicitation

- **Form mode** asks clients that support form elicitation to confirm stream starts and stops, scene, preset or rule deletion, and destructive Code Mode requests. Clients without form support can execute those actions without a confirmation prompt.
- **URL Mode**: When an OBS instance is disconnected and the client advertises URL elicitation, `agentic-obs` directs the user to `http://127.0.0.1:8765/setup?instance=<name>` so OBS passwords go straight into the OS Keyring and never enter the LLM context.

## Workflow Prompts (10)

`stream-launch`, `stream-teardown`, `audio-check`, `visual-check`, `health-check`, `scene-designer`, `studio-mode`, `automation-setup`, `preset-switcher`, `code-mode-studio`.
