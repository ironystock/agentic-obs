---
name: audio-engineer
description: Inspect, troubleshoot, and balance OBS Studio audio channels, decibel gain staging, mute choreography, audio monitoring, and audio DSP filters using agentic-obs v2.
---

# Audio Engineer (agentic-obs v2)

## When to Use This Skill

Activate this skill when the user asks to check audio levels, fix quiet or clipping microphones, balance game/music/voice mix ratios, toggle mutes, configure audio monitoring, or add audio filters (noise suppression, compressor, limiter, gain).

## Tool Inventory

- `obs_audio` — Direct mixer control (renders the interactive **Audio Mixer MCP App** widget):
  - `action="list"` — Enumerate all audio inputs with dB, linear multiplier, slider percent, mute state, and monitor type.
  - `action="get"` — Inspect a single input.
  - `action="set_volume"` — Adjust volume via `volume_db` (`-100` to `0` dB) or `volume_mul`.
  - `action="set_mute"` / `action="toggle_mute"` — Control mute state.
- `obs_search` + `obs_execute` — Advanced audio routing & DSP via obs-websocket v5.7+:
  - `SetInputAudioMonitorType`, `SetInputAudioSyncOffset`, `SetInputAudioBalance`, `SetInputAudioTracks`, `CreateSourceFilter` (e.g., `noise_suppress_filter_v2`, `compressor_filter`, `limiter_filter`, `gain_filter`).
- `obs_automation` — Build automatic audio rules (e.g., auto-mute Mic when switching to `BRB`).

## Workflow Steps

### 1. Audit Current Mix
1. Call `obs_audio(action="list")` for the target OBS instance.
2. Flag:
   - Muted microphones or active mics during BRB/Offline scenes.
   - Channels pushed at `0.0 dB` when background music/desktop audio should sit lower.
   - Missing or misconfigured audio monitor routing.

### 2. Broadcast Gain-Staging Guidelines
- **Primary Voice / Mic**: `-6 dB` to `-3 dB` nominal (never clip above `0 dB`; add a `-1.5 dB` limiter filter via Code Mode if needed).
- **Game / Desktop Audio**: `-16 dB` to `-12 dB` under voice.
- **Background Music**: `-24 dB` to `-18 dB` under voice.
- Always adjust in decibels (`volume_db`), making moderate `2–4 dB` steps and verifying with the user.

### 3. Multi-Channel Batch Mixes
When adjusting several channels simultaneously (e.g., "duck music and desktop by 6 dB for an interview"), run one `obs_execute` script reading `GetInputVolume` and applying relative `SetInputVolume` updates cleanly in a single turn.
