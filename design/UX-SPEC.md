# Tally interface specification for agentic-obs v2

The [Tally logo](logo.svg) pairs a terminal prompt with a camera’s tally light. These rules apply to the web dashboard, embedded MCP Apps and terminal.

## 1. Design principles

1. **Separate the mark from live state.** Use the fixed key on the left and labeled status indicators on the right. ON AIR tracks streaming, REC tracks recording and Program identifies the output scene even when the stream is offline.
2. **Keep the console readable.** The dashboard and widgets use dark surfaces and local fonts. The terminal adapts to the reported background with `tea.BackgroundColorMsg` and `lipgloss.LightDark`.
3. **Name the connection.** SSE SYNCED describes the event channel. OBS has its own connection indicator. MCP Apps receive tool results from the host and the TUI reads the OBS manager.
4. **Keep credentials local.** Direct password entry to the setup page or masked wizard input. For MCP tools that need confirmation, use SEP-2322 input requests.

## 2. Color tokens

| Role | Dark | Light terminal | Usage |
| --- | --- | --- | --- |
| Ink | `#090A0B` | Terminal default | Canvas |
| Panel | `#141517` | `#F7F5EF` | Cards, header, mixer strips |
| Raised | `#222326` | Terminal default | Web controls and toasts |
| Line | `#36373A` | `#D6D5D1` | Dividers and borders |
| Tally | `#FF4028` | `#B82714` | Program ring, selected tab, action fill |
| Signal | `#FF806C` | `#B82714` | Alerts and focus |
| Teal | `#2DD4BF` | `#0D9488` | Preview and connection |
| Amber | `#F59E0B` | `#D97706` | Recording |
| Chalk | `#F7F5EF` | `#090A0B` | Primary text |
| Muted | `#ADAEAF` | `#58595B` | Timestamps and hints |

## 3. Typography & Layout Rules

- Set web controls in Space Grotesk and labels in IBM Plex Mono. Keep Unbounded in the outlined wordmark. Use system fonts on the local setup form and the user’s terminal font in Charm.
- **Numeric Telemetry** — Always use `tabular-nums` (`font-variant-numeric: tabular-nums`) for FPS, frame time (ms), CPU %, memory MB, dB values, and timecodes so live updates never jitter horizontally.
- **Audio Faders**: Logarithmic slider curve matching OBS perceptual gain (`db = 30 * log10(percent / 100)`, `-60 dB` floor → `0 dB` ceiling) across both Web SPA and Audio Mixer MCP App.
- **Responsive Grid**:
  - Header: sticky, wrapping brand + multi-instance selector + SSE indicator + 5 view tabs (`Control`, `Audio`, `Automation`, `Visual`, `Activity`).
  - Scene Grid: `1 / 2 / 3` columns (`aspect-video` cached thumbnails, `PROGRAM` tally red ring, `PREVIEW` teal ring, `Cut` / `Stage` actions).

## 4. Platform Surface Specifications

### Web Broadcast Control Room (`web/` → `internal/web/dist/`)
- Single-page React 19 app communicating exclusively with `/api/v1/*` and live `/api/v1/events` SSE.
- Embedded canonical Markdown docs rendered safely via `goldmark` + `bluemonday` inside the **Activity** tab.
- Local `/setup` page uses the Tally logo, palette and focus styles for MCP URL-mode setup.

### Embedded MCP Apps (`io.modelcontextprotocol/ui`)
Four self-contained single-file HTML bundles (`vite-plugin-singlefile`, `text/html;profile=mcp-app`):
1. `ui://agentic-obs/status-dashboard` (`obs_status`) — Telemetry tiles, tally badges, multi-instance health.
2. `ui://agentic-obs/scene-preview` (`obs_scenes`) — Interactive scene switcher & Studio Mode staging via `app.callServerTool("obs_scenes", ...)`.
3. `ui://agentic-obs/audio-mixer` (`obs_audio`) — Logarithmic dB faders & mute toggles via `app.callServerTool("obs_audio", ...)`.
4. `ui://agentic-obs/screenshot-gallery` (`obs_screenshots`) — Live visual monitor grid & snapshot refresh.

### Live Charm v2 Terminal TUI (`agentic-obs tui` & `agentic-obs setup`)
- Full alt-screen `bubbletea/v2` view (`v.AltScreen = true`, dynamic `v.WindowTitle`) with 5 tabs (`1`–`5` / `Tab`), multi-instance switching (`[` / `]`), keyboard-first controls (`Enter` cut, `p` stage, `t` transition, `s` studio mode, `r` record, `m` mute, `+/-` ±3 dB, `Space` toggle rule), and scrollable `glamour/v2` embedded documentation.
- Interactive `huh/v2` setup wizard with masked password input (`EchoModePassword`), validation, live OBS dial check, and copy-pasteable MCP client snippets.
