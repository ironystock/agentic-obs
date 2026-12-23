# Quick Start Guide

Get `agentic-obs` v2 connected to OBS Studio (v30–33+) and your MCP client in under 2 minutes.

## 1. Enable OBS WebSocket Server

In OBS Studio:
1. Open **Tools → WebSocket Server Settings**.
2. Check **Enable WebSocket server** (default port `4455`).
3. Note or set your **Server Password** (optional if local-only, recommended).

## 2. Run the Interactive Setup Wizard

```bash
agentic-obs setup
```

The Charm `huh/v2` wizard prompts for your OBS host, port, password (saved directly into your OS Keyring — never stored plaintext in SQLite), tool profile (`hybrid`, `code`, or `direct`), and web dashboard port, tests live OBS connectivity, and prints ready-to-paste MCP client snippets.

## 3. Verify Everything with Doctor

```bash
agentic-obs doctor
```

`doctor` checks your `config.toml`, OS Keyring accessibility, SQLite schema version, embedded MCP Apps & Agent Skills bundles, and live connectivity to every configured OBS instance.

## 4. Connect Your MCP Client

### Claude Desktop / Cursor (stdio)

```json
{
  "mcpServers": {
    "agentic-obs": {
      "command": "agentic-obs",
      "args": ["serve"]
    }
  }
}
```

> Bare `agentic-obs` also defaults to `serve` for minimal config.

### Streamable HTTP (MCP `2026-07-28`)

Start `agentic-obs` with Streamable HTTP enabled:

```bash
agentic-obs serve --transport both --web-addr 127.0.0.1:8765
```

- **MCP Endpoint**: `http://127.0.0.1:8765/mcp`
- **Server Card**: `http://127.0.0.1:8765/.well-known/mcp/server-card.json`
- **Broadcast Control Room Dashboard**: `http://127.0.0.1:8765/`

## 5. Multi-Instance OBS Setup (Optional)

Edit your `config.toml` (find its path with `agentic-obs config path`):

```toml
[obs]
default_instance = "default"

[obs.instances.default]
host = "127.0.0.1"
port = 4455
scheme = "ws"
use_keyring = true

[obs.instances.stream-pc]
host = "192.168.1.50"
port = 4455
scheme = "ws"
use_keyring = true
```

Any MCP tool or `obs_execute` script accepts an optional `instance` parameter (`"stream-pc"`, or `"*"` on `obs_status`). Omit `instance` to target `"default"`.
