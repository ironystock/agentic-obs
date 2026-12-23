---
name: preset-manager
description: Save, inspect, compare, rename, apply, and clean up named OBS scene source-visibility presets scoped per OBS instance using agentic-obs v2.
---

# Preset Manager (agentic-obs v2)

## When to Use This Skill

Activate this skill when the user wants to snapshot source visibility configurations within a scene, rapidly toggle between visual modes (e.g., "Full Cam", "Screen + Cam", "Clean Capture"), rename or organize presets, or audit what a preset changes before applying it.

## Tool Inventory

- `obs_presets` — Full preset lifecycle (multi-instance scoped via optional `instance`):
  - `action="list"` — List presets (optionally filtered by `scene_name` or `instance`).
  - `action="get"` — Inspect every source visibility entry stored in a preset.
  - `action="save"` — Capture current visibility states of all sources in `scene_name` as `preset_name`.
  - `action="apply"` — Apply saved visibility states to the scene in OBS.
  - `action="rename"` — Rename `preset_name` to `new_name`.
  - `action="delete"` — Permanently delete a preset (triggers MCP SEP-2322 Form confirmation).
- `obs_scenes` — Inspect live scene items (`action="get"`) before or after applying presets.
- `obs_screenshots` — Capture a confirmation frame (`action="capture"`) after applying a preset.

## Workflow Steps

### 1. Save Clean, Descriptive Snapshots
- Use consistent `<scene>-<mode>` naming (e.g., `gaming-webcam-corner`, `gaming-clean`, `podcast-dual-cam`).
- Before overwriting an existing preset, call `obs_presets(action="list")` to avoid naming collisions.

### 2. Inspect Before Applying on Air
1. Call `obs_presets(action="get", preset_name="...")` to verify which sources will become visible or hidden.
2. Call `obs_presets(action="apply", preset_name="...")`.
3. Optionally verify the rendered scene via `obs_screenshots(action="capture", source_name="<scene>")`.

### 3. Batch Preset Operations
In Code Mode (`obs_execute`), presets are directly available via `obs.presets.list()`, `obs.presets.save(name, scene)`, and `obs.presets.apply(name)` so you can chain scene switches + preset applications + audio changes atomically.
