# Troubleshooting & Diagnostics

## Start with `agentic-obs doctor`

```bash
agentic-obs doctor
# Machine-readable JSON output:
agentic-obs doctor --json
```

`doctor` validates your `config.toml`, OS Keyring, SQLite database & schema version, embedded MCP Apps/Skills bundles, and live connectivity to every configured OBS instance.

## Common Issues

### OBS Instance Shows Offline / Unreachable
1. Confirm OBS Studio is running and **Tools → WebSocket Server Settings → Enable WebSocket server** is checked.
2. Verify host & port (`agentic-obs config show`; default `127.0.0.1:4455`).
3. If OBS has a password configured, run `agentic-obs setup` or visit `http://127.0.0.1:8765/setup` to save the password into your OS Keyring.
4. Note: `agentic-obs serve` starts even while OBS is closed and automatically reconnects with exponential backoff once OBS launches.

### MCP Client Connection Errors (stdio)
- Run `agentic-obs serve --log-level debug --log-file /tmp/agentic-obs.log` to inspect detailed structured `slog` logs without touching stdout.
- Ensure no shell profile prints banners when invoking `agentic-obs`.

### Streamable HTTP `/mcp` Returns `401 Unauthorized` or `403 Forbidden`
- **401**: `web.auth_token` is configured; send `Authorization: Bearer <token>`.
- **403**: Cross-origin browser request blocked by `http.NewCrossOriginProtection()` or localhost DNS-rebinding guard. Add trusted browser origins to `web.allowed_origins` in `config.toml`.

### Keyring unavailable
If a keyring write fails, a password entered during setup can end up in `config.toml`. Find the file with `agentic-obs config path` and remove any saved `password` field before sharing it. On machines without a working keyring, leave the wizard’s password field blank and supply credentials through the server process environment.
- `AGENTIC_OBS_PASSWORD` (for `default_instance`)
- `AGENTIC_OBS_INSTANCE_<NAME>_PASSWORD` (for named instances, e.g., `AGENTIC_OBS_INSTANCE_STREAM_PC_PASSWORD`)

### Web Port `8765` Already in Use
Override with `--web-addr 127.0.0.1:8766` (or `AGENTIC_OBS_WEB_PORT=8766`, or `--web=false` for stdio-only mode).
