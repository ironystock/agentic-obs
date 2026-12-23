# Visual Monitoring & Screenshots

`agentic-obs` v2 gives multimodal AI agents direct visual sight into your OBS broadcast using two complementary mechanisms.

## 1. Instant Multimodal Capture (`obs_screenshots` → `capture`)

Ask your AI agent to inspect any live scene or source on demand:

```json
{
  "action": "capture",
  "source_name": "Gaming",
  "image_format": "jpg",
  "width": 1280,
  "quality": 80
}
```

The tool returns **both** an inline MCP `ImageContent` frame (for immediate visual inspection by multimodal LLMs) and structured metadata (MIME type, size in bytes, OBS instance).

## 2. Periodic Background Visual Monitoring

Create persistent monitoring targets with `obs_screenshots(action="create_source")`:

- Captures frames in the background on a configurable `cadence_ms` (e.g., `5000` ms) per OBS instance.
- Stores **raw binary `BLOB`** images directly in SQLite (saving ~33% space vs. v1's base64 text storage) and automatically prunes older frames beyond `storage.max_screenshots_per_source`.
- Uses adaptive error backoff when OBS is temporarily disconnected or a source is hidden.
- Exposed via:
  - **MCP Resource**: `obs://{instance}/screenshot/{name}`
  - **HTTP Endpoint**: `GET /screenshot/{name}?instance={instance}`
  - **Visual Monitor MCP App** (`ui://agentic-obs/screenshot-gallery`) and Web Dashboard **Visual** tab.

## Managing Cadence & Cleanup

- Adjust capture speed live with `obs_screenshots(action="configure_cadence", name="...", cadence_ms=10000)`.
- Stop and remove a monitoring source (cascading its stored frames) with `obs_screenshots(action="remove_source", name="...")`.
