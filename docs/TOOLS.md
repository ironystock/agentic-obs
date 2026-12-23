# Hybrid Tools & Code Mode Reference

The default profile exposes 14 tools. Use a direct tool for a common OBS action or search the WebSocket catalog and compose several requests in JavaScript.

## Tool Profiles (`--tool-profile`)

| Profile | Registered Tools | Best For |
|---------|------------------|----------|
| `hybrid` *(default)* | 10 curated direct tools + `obs_search` + `obs_execute` + `obs_tool_groups` + `obs_help` (14 total) | Direct controls and scripting in the same session |
| `code` | `obs_search` + `obs_execute` + 4 MCP App UI entrypoints (`obs_status`, `obs_scenes`, `obs_audio`, `obs_screenshots`) + 2 meta (8 total) | Minimal LLM context window footprint |
| `direct` | 10 curated direct tools + 2 meta (12 total) | Sessions that start with scripting tools hidden |

Toggle groups or switch profiles at runtime using `obs_tool_groups` (emits `notifications/tools/list_changed`). Use client permissions to restrict access to tools, including profile changes.

## Curated Direct Tools (10)

Actions marked **confirmed** request confirmation from clients that support MCP form elicitation. With other clients, these actions can proceed without a prompt.

| Tool | Group | MCP App Widget | Actions / Purpose |
|------|-------|----------------|-------------------|
| `obs_status` | `core` | `status-dashboard` | Live connection state, FPS/frame time, CPU/RAM, stream/record status (pass `instance: "*"` for all instances) |
| `obs_scenes` | `scenes` | `scene-preview` | `list`, `get`, `switch`, `create`, `remove` (confirmed), `preview`, `studio_mode` (supports OBS 30–33 `canvas_uuid`) |
| `obs_audio` | `audio` | `audio-mixer` | `list`, `get`, `set_volume` (`volume_db` / `volume_mul`), `set_mute`, `toggle_mute` |
| `obs_stream` | `core` | — | `status`, `start` (confirmed), `stop` (confirmed) |
| `obs_record` | `core` | — | `status`, `start`, `stop`, `pause`, `resume`, `split` (OBS 30+) |
| `obs_output` | `core` | — | `virtual_cam_status`, `toggle_virtual_cam`, `replay_status`, `toggle_replay`, `save_replay`, `last_replay`, `list_transitions`, `set_transition`, `trigger_transition`, `list_hotkeys`, `trigger_hotkey` |
| `obs_screenshots` | `visual` | `screenshot-gallery` | `capture` (returns inline `ImageContent`), `list_sources`, `create_source`, `remove_source`, `configure_cadence` |
| `obs_presets` | `presets` | — | `list`, `get`, `save`, `apply`, `rename`, `delete` (confirmed) |
| `obs_automation` | `automation` | — | `list`, `get`, `create`, `update`, `delete` (confirmed), `enable`, `disable`, `trigger` (`async: true` → durable MCP Task), `executions` |
| `obs_canvases` | `canvases` | — | List OBS 30–33 canvases and UUIDs |

## Code Mode Tools (2)

### `obs_search(query?, category?, limit?)`
Searches the auto-discovered catalog of **~140+ obs-websocket v5.7+ requests** (via reflection over `goobs v1.11.1`) plus built-in sandbox helpers. Returns exact request names, categories, parameter fields, response fields, and destructive flags.

### `obs_execute(code, instance?, dry_run?)`
Runs a JavaScript function body in a Goja sandbox. Use `return` to send structured data back to the client. The default limits are 5 seconds and 64 calls per script, configurable with `timeout_ms` and `max_calls`.

With `dry_run: true`, `obs.call` records the intended request and returns a placeholder. The trace shows the path taken with those placeholders. Check any branches that depend on live OBS responses separately.

Available sandbox bindings:
- `obs.call(requestType, params?, instance?)` — Invoke any obs-websocket v5.7+ request.
- `obs.batch(requests, haltOnFailure?, instance?)` — Run requests in order. Earlier changes remain in effect if a later request fails.
- `obs.instances()` — Return connection records. Read each record’s `instance` field for its name.
- `obs.presets.list(scene?, instance?)`, `obs.presets.apply(name, instance?)` — Save presets with the direct `obs_presets` tool.
- `obs.automation.list()`, `obs.automation.trigger(name)`
- `obs.screenshots.list()`
- `obs.sleep(ms)` — Bounded context-cancellable delay.
- `console.log(...)` — Captured into structured `logs`.

> **Confirmation in Code Mode** — Requests marked `destructive` by `obs_search`, including `StartStream`, `StopStream`, and `RemoveScene`, use the same client-dependent confirmation flow as direct tools. Calls earlier in the script may already have changed OBS when a prompt appears.

## Meta Tools (2)

- `obs_tool_groups` — `get`, `set_group`, or `set_profile` (live dynamic `AddTool`/`RemoveTools`).
- `obs_help` — Built-in topic guidance (`overview`, `codemode`, `extensions`, `multi-instance`).
