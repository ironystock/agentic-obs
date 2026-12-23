# Hybrid Tools & Code Mode Reference

`agentic-obs` v2 replaces v1's sprawling 81 flat tools with a balanced **Hybrid Tool Surface** (**14 tools** by default) that delivers **100% obs-websocket v5.7+ coverage** at a fraction of the token budget.

## Tool Profiles (`--tool-profile`)

| Profile | Registered Tools | Best For |
|---------|------------------|----------|
| `hybrid` *(default)* | 10 curated direct tools + `obs_search` + `obs_execute` + `obs_tool_groups` + `obs_help` (14 total) | Best all-around balance of UI widgets, safety, and zero API gaps |
| `code` | `obs_search` + `obs_execute` + 4 MCP App UI entrypoints (`obs_status`, `obs_scenes`, `obs_audio`, `obs_screenshots`) + 2 meta (8 total) | Minimal LLM context window footprint |
| `direct` | 10 curated direct tools + 2 meta (12 total) | Environments prohibiting sandboxed JS execution |

Toggle groups or switch profiles live at runtime using `obs_tool_groups` (emits `notifications/tools/list_changed`).

## Curated Direct Tools (10)

| Tool | Group | MCP App Widget | Actions / Purpose |
|------|-------|----------------|-------------------|
| `obs_status` | `core` | `status-dashboard` | Live connection state, FPS/frame time, CPU/RAM, stream/record status (pass `instance: "*"` for all instances) |
| `obs_scenes` | `scenes` | `scene-preview` | `list`, `get`, `switch`, `create`, `remove` (confirmed), `preview`, `studio_mode` (supports OBS 30–33 `canvas_uuid`) |
| `obs_audio` | `audio` | `audio-mixer` | `list`, `get`, `set_volume` (`volume_db` / `volume_mul`), `set_mute`, `toggle_mute` |
| `obs_stream` | `core` | — | `status`, `start` (confirmed), `stop` (confirmed) |
| `obs_record` | `core` | — | `status`, `start`, `stop`, `pause`, `resume`, `split` (OBS 30+) |
| `obs_output` | `core` | — | Virtual Cam, Replay Buffer (`save_replay`, `last_replay`), Transitions (`list`, `set`, `trigger`), Hotkeys (`list`, `trigger`) |
| `obs_screenshots` | `visual` | `screenshot-gallery` | `capture` (returns inline `ImageContent`), `list_sources`, `create_source`, `remove_source`, `configure_cadence` |
| `obs_presets` | `presets` | — | `list`, `get`, `save`, `apply`, `rename`, `delete` (confirmed) |
| `obs_automation` | `automation` | — | `list`, `get`, `create`, `update`, `delete` (confirmed), `enable`, `disable`, `trigger` (`async: true` → durable MCP Task), `executions` |
| `obs_canvases` | `canvases` | — | List OBS 30–33 canvases and UUIDs |

## Code Mode Tools (2)

### `obs_search(query?, category?, limit?)`
Searches the auto-discovered catalog of **~140+ obs-websocket v5.7+ requests** (via reflection over `goobs v1.11.1`) plus built-in sandbox helpers. Returns exact request names, categories, parameter fields, response fields, and destructive flags.

### `obs_execute(code, instance?, dry_run?)`
Runs agent-authored JavaScript inside an isolated pure-Go `dop251/goja` sandbox (no filesystem, network, OS, or secret access; configurable `timeout_ms` and `max_calls` budget).

Available sandbox bindings:
- `obs.call(requestType, params?, instance?)` — Invoke any obs-websocket v5.7+ request.
- `obs.batch(requests, haltOnFailure?, instance?)` — Execute an atomic sequence of requests.
- `obs.instances()` — List configured OBS instance names.
- `obs.presets.list(scene?)`, `obs.presets.save(name, scene)`, `obs.presets.apply(name)`
- `obs.automation.list()`, `obs.automation.trigger(name)`
- `obs.screenshots.list()`
- `obs.sleep(ms)` — Bounded context-cancellable delay.
- `console.log(...)` — Captured into structured `logs`.

> **Unified Destructive Guard**: Destructive requests (`StartStream`, `StopStream`, `ToggleStream`, `RemoveScene`, `RemoveInput`, `RemoveSceneItem`, `RemoveSourceFilter`, `RemoveProfile`, `SetCurrentProfile`, `SetCurrentSceneCollection`, `SetStreamServiceSettings`) trigger the **exact same MCP SEP-2322 Form Elicitation confirmation** inside `obs_execute` as they do in Direct Tools!

## Meta Tools (2)

- `obs_tool_groups` — `get`, `set_group`, or `set_profile` (live dynamic `AddTool`/`RemoveTools`).
- `obs_help` — Built-in topic guidance (`overview`, `codemode`, `extensions`, `multi-instance`).
