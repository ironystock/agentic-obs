<img src="design/brand/tally/banner.jpg" width="100%" alt="agentic-obs — Your agent on the switcher.">

# Run OBS Studio from a prompt

[![M8ven Score](https://m8ven.ai/badge/mcp/ironystock/agentic-obs)](https://m8ven.ai/mcp/ironystock/agentic-obs?s=readme)

**agentic-obs** connects your AI client to OBS Studio through a local Model Context Protocol (MCP) server. Use it on a single laptop or control a streaming PC from your gaming rig.

> “What’s on air? Show me a frame of the current scene and list the muted inputs. Leave everything as it is.”

Your agent can read the mixer and bring a screenshot back into the conversation. You can also switch scenes from the web dashboard or terminal, or build your own panel with the HTTP API.

[Download v2](https://github.com/ironystock/agentic-obs/releases/latest) · [Quick start](docs/QUICKSTART.md) · [MCP tools](docs/TOOLS.md) · [HTTP API](docs/API.md) · [Troubleshooting](docs/TROUBLESHOOTING.md)

## Connect OBS

1. Extract the release for Windows, macOS (`darwin`), or Linux and put the directory containing `agentic-obs` on your `PATH`. You can also [install from source](#build-from-source).
2. In OBS Studio 30 or later, open **Tools → WebSocket Server Settings**. Enable the server, keep authentication on, and note the password. The default address is `127.0.0.1:4455`.
3. Run the wizard and enter the password there. Keep the default `hybrid` profile to try all the examples below. Then check the connection.

```sh
agentic-obs setup
agentic-obs doctor
```

Look for `[OK]` beside `obs:default`. A warning here means OBS is unreachable even if the other checks pass. If the keyring check warns, see [credential setup](docs/TROUBLESHOOTING.md).

### Let your AI client start the server

For clients that use an `mcpServers` JSON object, merge this entry into the client configuration and restart the client. It launches `agentic-obs` over stdio. If the client can’t find the executable, use its absolute path for `command`.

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

With the defaults, the same process serves the [dashboard](http://127.0.0.1:8765/) and `/mcp` on localhost. For stdio alone, use `"args": ["serve", "--web=false"]`.

### Or run the server yourself

For a dashboard that stays up when your AI client closes, start one server in a terminal and leave it running.

```sh
agentic-obs serve --transport http
```

Open [the control room](http://127.0.0.1:8765/) or point a Streamable HTTP client at `http://127.0.0.1:8765/mcp`. Choose one launch method so two processes don’t compete for port `8765`.

## Rehearse a scene change

Try the opening prompt while you’re off air. Your agent should call `obs_status`, `obs_screenshots`, and `obs_audio`. Check the result against OBS, then try these cues with a scene from your collection. **Preview** is the shot you’re preparing. **Program** is what viewers see.

| Cue | What to ask your agent |
| --- | --- |
| Stage | “Enable Studio Mode and put Gameplay in Preview. Leave Program alone.” |
| Check | “Show me a frame of Gameplay. Does the webcam cover the scoreboard?” |
| Take | “Transition Preview to Program now. Tell me which scene is on Program.” |

In the terminal, run `agentic-obs tui`. On the Studio tab, press `s` to toggle Studio Mode, use the arrow keys to select a scene, press `p` to preview, and `t` to transition. **Enter switches Program immediately.**

> **Before going live** — Scene switches and mixer changes can take effect immediately. If your client lacks MCP form elicitation, even starting a stream, stopping it, or removing a scene can proceed without a confirmation prompt. Set tool approvals in your client and check what’s visible before sharing screenshots with a model.

## Give an agent the right tools

Choose an initial profile with `--tool-profile`. Each includes `obs_help` and `obs_tool_groups`, which can change the profile at runtime. Counts assume all groups are enabled.

| Profile | Tools | Use it for |
| --- | ---: | --- |
| `hybrid` | 14 | Direct controls for common cues plus Code Mode for custom sequences |
| `direct` | 12 | Scenes, audio, streaming, recording, outputs, screenshots, presets, automation, canvases, and status |
| `code` | 8 | Code Mode plus status, scenes, audio, and screenshots |

The server targets MCP `2026-07-28`. Clients with MCP Apps can display a status dashboard, scene preview, audio mixer, and screenshot gallery. Agents can also use [five workflow skills](skills/README.md) and [built-in prompts, resources, and background tasks](docs/RESOURCES.md).

For a two-PC setup, call `obs_status` with `{"instance":"*"}` to see both machines. Target one by name, for example `obs_scenes` with `{"action":"list","instance":"stream-pc"}`. See the [multi-instance configuration](examples/config.multi-instance.toml).

### Check a cue in JavaScript

Call `obs_search` with `{"query":"GetSceneList"}` to discover the response fields. Then pass this JavaScript as the `code` argument to `obs_execute` to check whether your next shot is already on air.

```js
const scenes = obs.call("GetSceneList", {});
const program = scenes.currentProgramSceneName;
const preview = scenes.currentPreviewSceneName;
return { program, preview, sameShot: preview ? preview === program : null };
```

If Preview is unavailable, `sameShot` is `null`. For scripts that change OBS, try `dry_run: true` first. It traces `obs.call` requests without sending them. Reads return placeholders, so branches that depend on live values may take a different path. See the [Code Mode reference](docs/TOOLS.md) and [recipes](examples/code-mode-recipes.js).

## Build a control panel

With the web server running, fetch a snapshot and then listen for changes. The event stream stays open until you stop it with Ctrl+C.

```sh
curl http://127.0.0.1:8765/api/v1/status
curl -N http://127.0.0.1:8765/api/v1/events
```

Check `instances[].connected` in the snapshot. The stream sends a `connected` event when the HTTP connection opens, even if OBS is offline. Use the [HTTP API](docs/API.md) for thumbnails, actions, and history, or [monitor a source](docs/SCREENSHOTS.md) on a schedule.

Keep the listener on loopback. The optional `AGENTIC_OBS_AUTH_TOKEN` protects `/api/*`, `/mcp`, and `/screenshot/*`. The setup page and [server card](http://127.0.0.1:8765/.well-known/mcp/server-card.json) remain accessible without that token.

## Build from source

From a checkout with Go 1.27 and your Go binary directory on `PATH`, run the following commands. The repository includes the compiled dashboard and MCP Apps.

```sh
go install ./cmd/agentic-obs
agentic-obs doctor --skip-obs
```

Run `agentic-obs setup` to connect OBS. The wizard uses your OS keyring for OBS passwords. Find `config.toml` with `agentic-obs config path`. SQLite holds presets, automation rules, action history, and captured frames.

[Build and test](docs/BUILD.md) · [Architecture](design/ARCHITECTURE.md) · [Changelog](CHANGELOG.md) · [MIT license](LICENSE)
