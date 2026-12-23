# agentic-obs v2 UX/UI Design Specification

> **Version 2.0 — Broadcast Control Room**  
> Applies to: **Web SPA** (`web/` — Vite 6 + React 19 + Tailwind v4), **MCP Apps** (`io.modelcontextprotocol/ui` via `@modelcontextprotocol/ext-apps/react`), and **Live Terminal TUI** (`internal/tui` — Charm v2 `bubbletea/v2` + `lipgloss/v2` + `huh/v2`).

## 1. Design Principles

1. **Broadcast Tally First**: Live on-air status (`PROGRAM` / `ON AIR`), preview staging (`PREVIEW`), and recording (`REC`) use unmistakable broadcast tally colors and never compete with decorative chrome.
2. **Dark-First, Adaptive Everywhere**: Low-glare dark canvas for studio/control-room monitors; MCP Apps inherit host theme CSS variables via `useHostStyles` / `useDocumentTheme`, and Charm v2 TUI adapts via `tea.BackgroundColorMsg` + `lipgloss.LightDark`.
3. **Real-Time Over Polling**: Web Dashboard subscribes to live Server-Sent Events (`/api/v1/events`); TUI connects directly to `obs.Manager`; MCP Apps bridge live host tool calls over JSON-RPC `postMessage`.
4. **Zero-Friction Safety**: Destructive live-broadcast actions require explicit confirmation (SEP-2322 Form Elicitation); OBS passwords are entered only in local `/setup` or `huh/v2` masked inputs straight into the OS Keyring.

## 2. Broadcast Control Room Color Tokens

| Semantic Role | Dark Hex | Light Fallback (TUI) | Usage |
|---------------|----------|----------------------|-------|
| **Canvas** | `#0B0F17` | Terminal default | Root dashboard & MCP App background |
| **Surface** | `#131926` | `#F1F5F9` | Cards, header bar, mixer strips |
| **Elevated Surface** | `#1A2234` | `#E2E8F0` | Interactive buttons, hover panels, toasts |
| **Border** | `#253047` | `#CBD5E1` | Hairline 1px card & input borders |
| **Program / Tally Red** | `#FF4664` | `#E11D48` | Active `PROGRAM` ring, `ON AIR` badge, primary CTA, mute alert |
| **Preview / Connected Teal** | `#14B8A6` | `#0D9488` | `PREVIEW` ring, `CONNECTED` / `SSE LIVE` status, active audio |
| **Recording Amber** | `#F59E0B` | `#D97706` | `REC` / `REC PAUSED` indicator, CPU/RAM metrics |
| **Primary Text** | `#E6EDF3` | `#0F172A` | Headings, active scene/channel names, tabular readouts |
| **Muted Text** | `#8B9BB4` | `#64748B` | Secondary labels, timestamps, shortcut hints |

## 3. Typography & Layout Rules

- **Numeric Telemetry**: Always use `tabular-nums` (`font-variant-numeric: tabular-nums`) for FPS, frame time (ms), CPU %, memory MB, dB values, and timecodes so live updates never jitter horizontally.
- **Audio Faders**: Logarithmic slider curve matching OBS perceptual gain (`db = 30 * log10(percent / 100)`, `-60 dB` floor → `0 dB` ceiling) across both Web SPA and Audio Mixer MCP App.
- **Responsive Grid**:
  - Header: sticky single-row brand + multi-instance selector + SSE indicator + 5 view tabs (`Control`, `Audio`, `Automation`, `Visual`, `Activity`).
  - Scene Grid: `1 / 2 / 3` columns (`aspect-video` cached thumbnails, `PROGRAM` coral ring, `PREVIEW` teal ring, `Cut` / `Stage` actions).

## 4. Platform Surface Specifications

### Web Broadcast Control Room (`web/` → `internal/web/dist/`)
- Single-page React 19 app communicating exclusively with `/api/v1/*` and live `/api/v1/events` SSE.
- Embedded canonical Markdown docs rendered safely via `goldmark` + `bluemonday` inside the **Activity** tab.
- Local `/setup` page uses the exact same Broadcast Control Room surface styling for seamless MCP URL-Mode Elicitation handoff.

### Embedded MCP Apps (`io.modelcontextprotocol/ui`)
Four self-contained single-file HTML bundles (`vite-plugin-singlefile`, `text/html;profile=mcp-app`):
1. `ui://agentic-obs/status-dashboard` (`obs_status`) — Telemetry tiles, tally badges, multi-instance health.
2. `ui://agentic-obs/scene-preview` (`obs_scenes`) — Interactive scene switcher & Studio Mode staging via `app.callServerTool("obs_scenes", ...)`.
3. `ui://agentic-obs/audio-mixer` (`obs_audio`) — Logarithmic dB faders & mute toggles via `app.callServerTool("obs_audio", ...)`.
4. `ui://agentic-obs/screenshot-gallery` (`obs_screenshots`) — Live visual monitor grid & snapshot refresh.

### Live Charm v2 Terminal TUI (`agentic-obs tui` & `agentic-obs setup`)
- Full alt-screen `bubbletea/v2` view (`v.AltScreen = true`, dynamic `v.WindowTitle`) with 5 tabs (`1`–`5` / `Tab`), multi-instance switching (`[` / `]`), keyboard-first controls (`Enter` cut, `p` stage, `t` transition, `s` studio mode, `r` record, `m` mute, `+/-` ±3 dB, `Space` toggle rule), and scrollable `glamour/v2` embedded documentation.
- Interactive `huh/v2` setup wizard with masked password input (`EchoModePassword`), validation, live OBS dial check, and copy-pasteable MCP client snippets.
