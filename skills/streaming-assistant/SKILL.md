---
name: streaming-assistant
description: Orchestrate pre-stream flight checks, live broadcast controls, recording, virtual camera, replay buffer highlights, and event/cron automation rules across one or more OBS Studio instances using agentic-obs v2.
---

# Streaming Assistant (agentic-obs v2)

## When to Use This Skill

Activate this skill when the user wants to prepare for a stream, manage an active live broadcast, capture replay highlights, toggle the virtual camera, inspect stream/CPU health, or create automation macros.

## Tool Inventory

- `obs_status` — Connection state, FPS/frame time, CPU/RAM, stream/record status (pass `instance: "*"` for all OBS instances).
- `obs_scenes` — `list`, `get`, `switch`, `create`, `remove`, `preview`, `studio_mode`.
- `obs_audio` — `list`, `get`, `set_volume`, `set_mute`, `toggle_mute`.
- `obs_stream` — `status`, `start`, `stop` (destructive calls trigger MCP SEP-2322 Form confirmation).
- `obs_record` — `status`, `start`, `stop`, `pause`, `resume`, `split`.
- `obs_output` — `virtual_cam_status`, `toggle_virtual_cam`, `replay_status`, `toggle_replay`, `save_replay`, `last_replay`, `list_transitions`, `set_transition`, `trigger_transition`, `list_hotkeys`, `trigger_hotkey`.
- `obs_presets` — `list`, `get`, `save`, `apply`, `rename`, `delete`.
- `obs_automation` — `list`, `get`, `create`, `update`, `delete`, `enable`, `disable`, `trigger` (`async: true` returns a durable MCP Task handle), `executions`.
- `obs_canvases` — Inspect OBS 30–33 multi-canvas layouts (e.g., main 16:9 + vertical 9:16).
- `obs_search` + `obs_execute` — Code Mode fallback for advanced obs-websocket v5.7+ requests (e.g., stream service settings, profiles, scene collections).

## Workflow Steps

### 1. Pre-Stream Flight Check
1. Call `obs_status` (or `obs_status(instance="*")` on dual-PC setups).
2. Call `obs_scenes(action="list")` and confirm the starting scene (e.g., "Starting Soon").
3. Call `obs_audio(action="list")` to verify microphones are unmuted and desktop/music levels are balanced.
4. Optionally call `obs_screenshots(action="capture", source_name="<starting scene>")` to visually confirm there is no black screen or clipped overlay.
5. Present a concise checklist and confirm before invoking `obs_stream(action="start")`.

### 2. Live Broadcast Operations
- Use `obs_output(action="save_replay")` to save highlights on cue and `obs_output(action="last_replay")` to report the saved clip path.
- Use `obs_record(action="split")` (OBS 30+) to split long recordings into clean chapter files without dropping frames.
- For multi-step show cues (e.g., "switch to BRB, mute mic, pause music"), either create a reusable rule via `obs_automation(action="create")` or run a single atomic `obs_execute` script.

### 3. Safe Post-Stream Teardown
1. **Always** switch to an Ending/Offline scene first (`obs_scenes(action="switch")`) before stopping the stream.
2. Call `obs_stream(action="stop")` and `obs_record(action="stop")` if recording is active.
3. Call `obs_status` to summarize dropped frames and session health.
