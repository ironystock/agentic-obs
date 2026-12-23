# Quick Start Guide

Extract the [latest release](https://github.com/ironystock/agentic-obs/releases/latest) and add the directory containing the executable to your `PATH`. Choose `darwin` for macOS, `windows` for Windows, or `linux` for Linux. Use `arm64` for Apple silicon and other ARM64 machines, or `x86_64` for Intel and AMD PCs.

## 1. Enable OBS WebSocket Server

In OBS Studio:
1. Open **Tools → WebSocket Server Settings**.
2. Check **Enable WebSocket server** (default port `4455`).
3. Keep authentication enabled and note the **Server Password** for the setup wizard.

## 2. Run the Interactive Setup Wizard

```bash
agentic-obs setup
```

Enter the OBS host, port, and password in the wizard. Use the default `hybrid` tool profile and keep the dashboard enabled to try all the controls. The wizard uses your OS keyring, offers to test OBS connectivity, and prints client configuration snippets. If you run without a keyring, see [Troubleshooting](TROUBLESHOOTING.md) for environment variables.

## 3. Verify Everything with Doctor

```bash
agentic-obs doctor
```

`doctor` checks your configuration, keyring, SQLite database, embedded apps and skills, and each OBS connection. Look for `[OK]` beside your instance name. A connection warning can still produce a successful exit code.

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

The client starts the server. The web listener also serves the dashboard and `/mcp` by default. Use `["serve", "--web=false"]` for stdio alone.

### Streamable HTTP (MCP `2026-07-28`)

To manage the process yourself, skip the stdio entry above and run this command in a terminal.

```bash
agentic-obs serve --transport http --web-addr 127.0.0.1:8765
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

Restart the server after saving the file. Pass `"instance": "stream-pc"` to an OBS control tool or `obs_execute` to target the second machine. Omit it to use the configured default. Call `obs_status` with `{"instance":"*"}` to check both.
