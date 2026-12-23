// Copy-pasteable recipes for the `obs_execute` Code Mode tool (pure-Go goja sandbox).
// Tip: pass `dry_run: true` first to preview every obs.call() before mutating OBS.

// ============================================================================
// 1. Lower Desktop and Music by 6 dB in one script. Changes apply in order.
// ============================================================================
/*
const targets = ["Desktop Audio", "Background Music"];
const changes = [];

for (const name of targets) {
  const vol = obs.call("GetInputVolume", { inputName: name });
  const nextDb = Math.max(-60, (vol.inputVolumeDb ?? -18) - 6);
  obs.call("SetInputVolume", { inputName: name, inputVolumeDb: nextDb });
  changes.push({ name, fromDb: vol.inputVolumeDb, toDb: nextDb });
}

return { ducked: changes };
*/

// ============================================================================
// 2. Position a Tally lower-third backdrop near the bottom of the canvas
// ============================================================================
/*
const sceneName = "Main";
const video = obs.call("GetVideoSettings", {});
const height = video.baseHeight || 1080;

const bg = obs.call("CreateInput", {
  sceneName,
  inputName: "LowerThird_BG",
  inputKind: "color_source_v3",
  inputSettings: { color: 0xcc171514, width: 640, height: 96 }, // Panel at 80% opacity
  sceneItemEnabled: true,
});

obs.call("SetSceneItemTransform", {
  sceneName,
  sceneItemId: bg.sceneItemId,
  sceneItemTransform: { positionX: 60, positionY: height - 156 },
});

return { sceneName, bgItemId: bg.sceneItemId, positionedAtY: height - 156 };
*/

// ============================================================================
// 3. Add a broadcast safety limiter filter (-1.5 dB) to a microphone
// ============================================================================
/*
obs.call("CreateSourceFilter", {
  sourceName: "Mic/Aux",
  filterName: "Broadcast Limiter",
  filterKind: "limiter_filter",
  filterSettings: { threshold: -1.5, release_time: 60 },
});
return { ok: true, filter: "Broadcast Limiter" };
*/

// ============================================================================
// 4. Multi-instance check: list OBS 30–33 canvases across every configured PC
// ============================================================================
/*
const summary = {};
for (const { instance: inst } of obs.instances()) {
  try {
    const res = obs.call("GetCanvasList", {}, inst);
    summary[inst] = res.canvases || [];
  } catch (err) {
    console.log("skipped instance", inst, String(err));
    summary[inst] = { error: String(err) };
  }
}
return summary;
*/
