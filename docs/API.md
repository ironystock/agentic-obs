# HTTP REST, SSE & Streamable HTTP API

When the embedded HTTP server is enabled (default `http://127.0.0.1:8765`), `agentic-obs` v2 serves the Broadcast Control Room SPA, versioned REST & SSE APIs, MCP Streamable HTTP, and local onboarding from a single Go `http.ServeMux`.

## Discovery & MCP Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/health` | Server health, version, and uptime |
| `GET` | `/.well-known/mcp/server-card.json` | Static MCP Server Card (transports, extensions, tool profile, skills, instances, auth) |
| `POST`/`GET`/`DELETE` | `/mcp` | MCP `2026-07-28` Streamable HTTP endpoint (stateful or `--stateless`) |
| `GET`/`POST` | `/setup` | Local URL-elicitation onboarding form saving OBS passwords straight to OS Keyring |

## Versioned REST & SSE Endpoints (`/api/v1/*`)

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/v1/status` | Multi-instance OBS status overview, version, uptime, endpoints |
| `GET` | `/api/v1/scenes?instance=&canvas_uuid=` | Scenes, Program/Preview state, Studio Mode, thumbnail URLs |
| `GET` | `/api/v1/scenes/{name}/thumbnail?instance=` | Cached scene JPEG/PNG thumbnail (`web.thumbnail_cache_sec`) |
| `GET` | `/api/v1/audio?instance=` | Audio inputs with dB, multiplier, slider percent, mute, and monitor state |
| `GET` | `/api/v1/automation` | Automation rules and recent executions |
| `GET` | `/api/v1/screenshots?instance=` | Configured periodic screenshot monitoring sources |
| `GET` | `/screenshot/{name}?instance=` | Latest raw binary screenshot image (path-traversal protected) |
| `GET` | `/api/v1/history?limit=&tool=` | Recent audited actions and aggregated tool statistics |
| `GET` | `/api/v1/docs` | Canonical embedded documentation catalog |
| `GET` | `/api/v1/docs/{name}` | Sanitized HTML rendering of a canonical document |
| `POST` | `/api/v1/actions` | Execute dashboard actions (`set_scene`, `set_preview_scene`, `trigger_transition`, `toggle_studio_mode`, `start_recording`, `stop_recording`, `toggle_mute`, `set_volume`, `toggle_rule`, `trigger_rule`) |
| `GET` | `/api/v1/events` | Real-time **Server-Sent Events (SSE)** stream of OBS `EventBus` notifications |

## Security

- **Origin / CSRF Protection**: Go stdlib `http.NewCrossOriginProtection()` blocks cross-origin state-changing browser requests while supporting explicit `web.allowed_origins`.
- **Optional Bearer Auth**: Set `web.auth_token` in `config.toml` (or `--auth-token` / `AGENTIC_OBS_AUTH_TOKEN`) to require constant-time `Authorization: Bearer <token>` on `/api/*`, `/mcp`, and `/screenshot/*` (and `?token=` for browser `EventSource` on `/api/v1/events`).
- **Headers**: `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: SAMEORIGIN`.
