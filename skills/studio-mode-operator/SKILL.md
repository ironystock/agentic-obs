---
name: studio-mode-operator
description: Direct two-scene preview/program OBS Studio Mode workflows — staging scenes privately, selecting transitions and durations, rehearsing layouts, and executing clean cuts or fades to program using agentic-obs v2.
---

# Studio Mode Operator (agentic-obs v2)

## When to Use This Skill

Activate this skill when the user wants to work in OBS Studio Mode: staging an upcoming scene in Preview without changing the live Program feed, rehearsing visual changes privately, configuring transition types/durations, and promoting Preview to Program on cue.

## Tool Inventory

- `obs_scenes` — Renders the interactive **Scene Switcher MCP App** widget:
  - `action="studio_mode"` (`enabled: true/false`, or omit to inspect).
  - `action="preview"` (`scene_name` to stage in Preview, or omit to inspect current Preview).
  - `action="list"` — Returns all scenes plus `current_program`, `current_preview`, and `studio_mode`.
  - `action="switch"` — Direct emergency Program cut (bypasses Preview).
- `obs_output` — Transition controls:
  - `action="list_transitions"` — List available transitions plus current transition & duration (ms).
  - `action="set_transition"` — Set `transition_name` and/or `duration_ms`.
  - `action="trigger_transition"` — Execute the configured transition from Preview → Program.
- `obs_screenshots` — `action="capture"` on the preview scene name to verify staged changes before going live.
- `obs_status` — Confirm live broadcast status and current Program/Preview scenes.

## Workflow Steps

### 1. Enter Studio Mode & Inspect State
1. Call `obs_scenes(action="list")` to check `studio_mode`, `current_program`, and `current_preview`.
2. If Studio Mode is disabled, call `obs_scenes(action="studio_mode", enabled=true)`.

### 2. Stage & Verify Privately
1. Call `obs_scenes(action="preview", scene_name="<next scene>")`.
2. Make any layout, visibility, or preset adjustments on `<next scene>` while Program stays untouched.
3. Optionally call `obs_screenshots(action="capture", source_name="<next scene>")` to confirm the staged frame looks clean.

### 3. Configure Transition & Take Live
1. Call `obs_output(action="list_transitions")` if changing transition style.
2. Call `obs_output(action="set_transition", transition_name="Fade", duration_ms=500)` as requested.
3. On cue, call `obs_output(action="trigger_transition")` to promote Preview → Program cleanly.

### Emergency Direct Cut
Only bypass Preview with `obs_scenes(action="switch")` if the user explicitly asks for an immediate cut (e.g., privacy leak or technical issue on Program).
