---
name: scene-designer
description: Design and compose OBS Studio visual layouts, text/image/color/browser overlays, scene item transforms, crops, blend modes, source filters, and multi-canvas layouts using agentic-obs v2 Code Mode and visual monitoring.
---

# Scene Designer (agentic-obs v2)

## When to Use This Skill

Activate this skill when the user wants to create or rearrange OBS overlays, build lower thirds or picture-in-picture webcam layouts, configure source crops/rotation/alignment, apply filters (chroma key, color correction, blur, noise suppression), or inspect visual layout quality.

## Core Strategy: Code Mode Composition + Visual Verification

Instead of burning 10–20 sequential tool calls to create sources and tweak transforms, use **Code Mode (`obs_search` + `obs_execute`)** to compose the entire layout in a single sandboxed JavaScript turn, then verify visually with `obs_screenshots`.

## Tool Inventory

- `obs_search` — Search all ~140+ obs-websocket v5.7+ requests by keyword (`"transform"`, `"filter"`, `"CreateInput"`, `"crop"`, `"blend"`, `"canvas"`).
- `obs_execute` — Run sandboxed JS with `obs.call(requestType, params, instance?)` and `obs.batch(requests, haltOnFailure?)`. Always preview complex destructive edits with `dry_run: true` first.
- `obs_scenes` — List, inspect (`action="get"` returns scene items with coordinates/scale/rotation), create, or switch scenes (supports `canvas_uuid` for OBS 30–33 vertical/custom canvases).
- `obs_canvases` — Discover canvas UUIDs on multi-canvas OBS setups.
- `obs_screenshots` — `action="capture"` returns an inline image so you can inspect the rendered result directly.

## Workflow Steps

### 1. Discover Exact Signatures
Call `obs_search(query="CreateInput")` or `obs_search(category="SceneItems")` / `obs_search(category="Filters")` to confirm exact obs-websocket v5.7+ parameter names (e.g., `sceneName`, `inputName`, `inputKind`, `inputSettings`, `sceneItemTransform`).

### 2. Position a lower third with `obs_execute`
Create a Tally panel as the backdrop for a lower third. The calls run in sequence, so check the scene before retrying a failed transform.
```javascript
const video = obs.call("GetVideoSettings", {});
const w = video.baseWidth || 1920;
const h = video.baseHeight || 1080;

const bg = obs.call("CreateInput", {
  sceneName: "Main",
  inputName: "LowerThird_BG",
  inputKind: "color_source_v3",
  inputSettings: { color: 0xcc171514, width: 640, height: 96 }, // Panel at 80% opacity
  sceneItemEnabled: true
});

obs.call("SetSceneItemTransform", {
  sceneName: "Main",
  sceneItemId: bg.sceneItemId,
  sceneItemTransform: { positionX: 60, positionY: h - 156 }
});
return { baseWidth: w, baseHeight: h, bgItemId: bg.sceneItemId };
```

### 3. Apply Filters Cleanly
Use `obs_search(category="Filters")` (`GetSourceFilterKindList`, `CreateSourceFilter`, `SetSourceFilterSettings`, `SetSourceFilterEnabled`) inside `obs_execute` to add chroma key, color correction, or noise suppression filters.

### 4. Visually Inspect
Call `obs_screenshots(action="capture", source_name="<scene>")` to check alignment, legibility, contrast, and margins, then iterate in a single follow-up `obs_execute` if needed.
