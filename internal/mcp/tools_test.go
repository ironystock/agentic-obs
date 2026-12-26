package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/ironystock/agentic-obs/v2/internal/codemode"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func callToolJSON[T any](t *testing.T, ctx context.Context, cs *mcpsdk.ClientSession, name string, args map[string]any) (*mcpsdk.CallToolResult, T) {
	t.Helper()
	res, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	require.NoError(t, err)
	require.False(t, res.IsError, "tool %s returned error: %+v", name, res.Content)

	raw, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	var out T
	require.NoError(t, json.Unmarshal(raw, &out))
	return res, out
}

func TestAllToolsExplicitBooleanAnnotations(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	type expectedHints struct {
		readOnly    bool
		destructive bool
		idempotent  bool
		openWorld   bool
	}

	expected := map[string]expectedHints{
		"obs_tool_groups": {readOnly: false, destructive: false, idempotent: true, openWorld: false},
		"obs_help":        {readOnly: true, destructive: false, idempotent: true, openWorld: false},
		"obs_search":      {readOnly: true, destructive: false, idempotent: true, openWorld: false},
		"obs_execute":     {readOnly: false, destructive: true, idempotent: false, openWorld: false},
		"obs_status":      {readOnly: true, destructive: false, idempotent: true, openWorld: false},
		"obs_scenes":      {readOnly: false, destructive: true, idempotent: false, openWorld: false},
		"obs_audio":       {readOnly: false, destructive: false, idempotent: false, openWorld: false},
		"obs_stream":      {readOnly: false, destructive: true, idempotent: false, openWorld: true},
		"obs_record":      {readOnly: false, destructive: false, idempotent: false, openWorld: false},
		"obs_output":      {readOnly: false, destructive: false, idempotent: false, openWorld: false},
		"obs_screenshots": {readOnly: false, destructive: true, idempotent: false, openWorld: false},
		"obs_presets":     {readOnly: false, destructive: true, idempotent: false, openWorld: false},
		"obs_automation":  {readOnly: false, destructive: true, idempotent: false, openWorld: false},
		"obs_canvases":    {readOnly: true, destructive: false, idempotent: true, openWorld: false},
	}

	toolsResp, err := cs.ListTools(ctx, nil)
	require.NoError(t, err)
	require.Len(t, toolsResp.Tools, len(expected))

	seen := make(map[string]bool, len(toolsResp.Tools))
	for _, tl := range toolsResp.Tools {
		seen[tl.Name] = true
		want, ok := expected[tl.Name]
		require.True(t, ok, "unexpected tool %q in tools/list", tl.Name)

		require.NotNil(t, tl.Annotations, "tool %s missing Annotations", tl.Name)
		require.NotNil(t, tl.Annotations.DestructiveHint, "tool %s missing DestructiveHint", tl.Name)
		require.NotNil(t, tl.Annotations.OpenWorldHint, "tool %s missing OpenWorldHint", tl.Name)

		assert.Equal(t, want.readOnly, tl.Annotations.ReadOnlyHint, "tool %s ReadOnlyHint", tl.Name)
		assert.Equal(t, want.destructive, *tl.Annotations.DestructiveHint, "tool %s DestructiveHint", tl.Name)
		assert.Equal(t, want.idempotent, tl.Annotations.IdempotentHint, "tool %s IdempotentHint", tl.Name)
		assert.Equal(t, want.openWorld, *tl.Annotations.OpenWorldHint, "tool %s OpenWorldHint", tl.Name)

		// Verify wire-level JSON contains all four hint keys as explicit booleans.
		raw, err := json.Marshal(tl.Annotations)
		require.NoError(t, err)
		var wire map[string]any
		require.NoError(t, json.Unmarshal(raw, &wire))

		for key, wantVal := range map[string]bool{
			"readOnlyHint":    want.readOnly,
			"destructiveHint": want.destructive,
			"idempotentHint":  want.idempotent,
			"openWorldHint":   want.openWorld,
		} {
			val, present := wire[key]
			require.True(t, present, "tool %s JSON annotations missing %q", tl.Name, key)
			b, isBool := val.(bool)
			require.True(t, isBool, "tool %s JSON annotation %q is not boolean: %T", tl.Name, key, val)
			assert.Equal(t, wantVal, b, "tool %s JSON annotation %q", tl.Name, key)
		}
	}

	for name := range expected {
		assert.True(t, seen[name], "expected tool %q missing from tools/list", name)
	}
}

func TestToolOBSToolGroups(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	_, got := callToolJSON[ToolGroupsOutput](t, ctx, cs, "obs_tool_groups", map[string]any{
		"action": "get",
	})
	assert.Equal(t, "hybrid", got.Profile)
	assert.True(t, got.Groups["canvases"])
	assert.Len(t, got.RegisteredTools, 14)

	// Disable canvases group and verify obs_canvases is unregistered.
	_, disabled := callToolJSON[ToolGroupsOutput](t, ctx, cs, "obs_tool_groups", map[string]any{
		"action":  "set_group",
		"group":   "canvases",
		"enabled": false,
	})
	assert.False(t, disabled.Groups["canvases"])
	assert.NotContains(t, disabled.RegisteredTools, "obs_canvases")
	assert.Len(t, disabled.RegisteredTools, 13)

	// Re-enable canvases group (and verify idempotency on repeat).
	_, enabled := callToolJSON[ToolGroupsOutput](t, ctx, cs, "obs_tool_groups", map[string]any{
		"action":  "set_group",
		"group":   "canvases",
		"enabled": true,
	})
	assert.True(t, enabled.Groups["canvases"])
	assert.Contains(t, enabled.RegisteredTools, "obs_canvases")

	// Switch to compact code profile (meta + code_mode + 4 UI entrypoints = 8 tools).
	_, codeProf := callToolJSON[ToolGroupsOutput](t, ctx, cs, "obs_tool_groups", map[string]any{
		"action":  "set_profile",
		"profile": "code",
	})
	assert.Equal(t, "code", codeProf.Profile)
	assert.Len(t, codeProf.RegisteredTools, 8)
	assert.Contains(t, codeProf.RegisteredTools, "obs_search")
	assert.Contains(t, codeProf.RegisteredTools, "obs_status")
	assert.NotContains(t, codeProf.RegisteredTools, "obs_stream")

	// Switch to direct profile (no obs_search / obs_execute).
	_, directProf := callToolJSON[ToolGroupsOutput](t, ctx, cs, "obs_tool_groups", map[string]any{
		"action":  "set_profile",
		"profile": "direct",
	})
	assert.Equal(t, "direct", directProf.Profile)
	assert.Len(t, directProf.RegisteredTools, 12)
	assert.NotContains(t, directProf.RegisteredTools, "obs_search")
	assert.NotContains(t, directProf.RegisteredTools, "obs_execute")

	// Invalid action returns an error result.
	errRes, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name:      "obs_tool_groups",
		Arguments: map[string]any{"action": "bogus"},
	})
	require.NoError(t, err)
	assert.True(t, errRes.IsError)
}

func TestToolOBSHelp(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	cases := []struct {
		topic   string
		wantTop string
		substr  string
	}{
		{"", "overview", "agentic-obs v2"},
		{"codemode", "codemode", "obs_execute"},
		{"extensions", "extensions", "io.modelcontextprotocol/skills"},
		{"multi-instance", "multi-instance", "stream-pc"},
	}

	for _, tc := range cases {
		args := map[string]any{}
		if tc.topic != "" {
			args["topic"] = tc.topic
		}
		_, out := callToolJSON[HelpOutput](t, ctx, cs, "obs_help", args)
		assert.Equal(t, tc.wantTop, out.Topic)
		assert.Contains(t, out.Content, tc.substr)
	}
}

func TestToolOBSSearch(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	_, out := callToolJSON[SearchOutput](t, ctx, cs, "obs_search", map[string]any{
		"query": "filter",
		"limit": 5,
	})
	assert.NotEmpty(t, out.Matches)
	assert.LessOrEqual(t, len(out.Matches), 5)
	assert.Equal(t, len(out.Matches), out.TotalFound)
	assert.NotEmpty(t, out.Categories)

	_, canvasOut := callToolJSON[SearchOutput](t, ctx, cs, "obs_search", map[string]any{
		"category": "Canvases",
	})
	assert.NotEmpty(t, canvasOut.Matches)
	for _, m := range canvasOut.Matches {
		assert.Equal(t, "Canvases", m.Category)
	}
}

func TestToolOBSExecute(t *testing.T) {
	ctx := context.Background()
	elicitCount := 0
	_, cs, _ := setupMCPTest(t, func(_ context.Context, _ *mcpsdk.ElicitRequest) (*mcpsdk.ElicitResult, error) {
		elicitCount++
		return &mcpsdk.ElicitResult{
			Action:  "accept",
			Content: map[string]any{"confirmed": true},
		}, nil
	})

	// Dry-run traces planned destructive calls without executing or eliciting.
	_, dryOut := callToolJSON[codemode.ExecuteResult](t, ctx, cs, "obs_execute", map[string]any{
		"code":    `console.log("planning"); return obs.call("StartStream", {});`,
		"dry_run": true,
	})
	assert.True(t, dryOut.DryRun)
	assert.Equal(t, []string{"planning"}, dryOut.Logs)
	require.Len(t, dryOut.Calls, 1)
	assert.Equal(t, "StartStream", dryOut.Calls[0].RequestType)
	assert.True(t, dryOut.Calls[0].DryRun)
	assert.Equal(t, 0, elicitCount)

	// Confirmed destructive call succeeds via Form Elicitation.
	_, execOut := callToolJSON[codemode.ExecuteResult](t, ctx, cs, "obs_execute", map[string]any{
		"code": `return obs.call("StartStream", {});`,
	})
	assert.False(t, execOut.DryRun)
	assert.Equal(t, 1, elicitCount)
	require.Len(t, execOut.Calls, 1)
	assert.True(t, execOut.Calls[0].Success)
}

func TestToolOBSStatus(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	// Default instance
	_, defOut := callToolJSON[StatusOutput](t, ctx, cs, "obs_status", map[string]any{})
	assert.Equal(t, "default", defOut.DefaultInstance)
	require.Len(t, defOut.Instances, 1)
	assert.Equal(t, "default", defOut.Instances[0].Instance)
	assert.True(t, defOut.Instances[0].Connected)
	assert.Equal(t, "Gaming", defOut.Instances[0].CurrentScene)

	// Wildcard returns all configured instances
	_, allOut := callToolJSON[StatusOutput](t, ctx, cs, "obs_status", map[string]any{
		"instance": "*",
	})
	require.Len(t, allOut.Instances, 2)

	// Specific named instance
	_, streamOut := callToolJSON[StatusOutput](t, ctx, cs, "obs_status", map[string]any{
		"instance": "stream-pc",
	})
	require.Len(t, streamOut.Instances, 1)
	assert.Equal(t, "stream-pc", streamOut.Instances[0].Instance)
}

func TestToolOBSScenes(t *testing.T) {
	ctx := context.Background()
	allowConfirm := false
	_, cs, _ := setupMCPTest(t, func(_ context.Context, _ *mcpsdk.ElicitRequest) (*mcpsdk.ElicitResult, error) {
		if allowConfirm {
			return &mcpsdk.ElicitResult{Action: "accept", Content: map[string]any{"confirmed": true}}, nil
		}
		return &mcpsdk.ElicitResult{Action: "decline"}, nil
	})

	// List
	_, listOut := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{"action": "list"})
	assert.Equal(t, "Gaming", listOut.CurrentProgram)
	assert.ElementsMatch(t, []string{"BRB", "Gaming", "Starting Soon"}, listOut.Scenes)

	// Get
	_, getOut := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{
		"action":     "get",
		"scene_name": "Gaming",
	})
	require.NotNil(t, getOut.Scene)
	assert.Len(t, getOut.Scene.Sources, 2)

	// Switch
	_, swOut := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{
		"action":     "switch",
		"scene_name": "BRB",
	})
	assert.Equal(t, "BRB", swOut.CurrentProgram)

	// Studio mode + Preview
	_, smOut := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{
		"action":  "studio_mode",
		"enabled": true,
	})
	require.NotNil(t, smOut.StudioMode)
	assert.True(t, *smOut.StudioMode)

	_, prevSet := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{
		"action":     "preview",
		"scene_name": "Starting Soon",
	})
	assert.Equal(t, "Starting Soon", prevSet.CurrentPreview)

	_, prevGet := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{
		"action": "preview",
	})
	assert.Equal(t, "Starting Soon", prevGet.CurrentPreview)

	// Create
	callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{
		"action":     "create",
		"scene_name": "Intermission",
	})

	// Remove declined -> scene remains
	_, declinedOut := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{
		"action":     "remove",
		"scene_name": "Intermission",
	})
	assert.Contains(t, declinedOut.Message, "cancelled")

	// Remove accepted -> scene deleted
	allowConfirm = true
	_, removedOut := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{
		"action":     "remove",
		"scene_name": "Intermission",
	})
	assert.Contains(t, removedOut.Message, "Removed")

	_, afterList := callToolJSON[ScenesOutput](t, ctx, cs, "obs_scenes", map[string]any{"action": "list"})
	assert.NotContains(t, afterList.Scenes, "Intermission")
}

func TestToolOBSAudio(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	// List
	_, listOut := callToolJSON[AudioOutput](t, ctx, cs, "obs_audio", map[string]any{"action": "list"})
	require.Len(t, listOut.Inputs, 2)

	// Set volume and verify with get
	callToolJSON[AudioOutput](t, ctx, cs, "obs_audio", map[string]any{
		"action":     "set_volume",
		"input_name": "Mic/Aux",
		"volume_db":  -12.5,
	})
	_, getOut := callToolJSON[AudioOutput](t, ctx, cs, "obs_audio", map[string]any{
		"action":     "get",
		"input_name": "Mic/Aux",
	})
	require.NotNil(t, getOut.Input)
	assert.InDelta(t, -12.5, getOut.Input.VolumeDB, 0.01)
	assert.False(t, getOut.Input.Muted)

	// Set mute
	callToolJSON[AudioOutput](t, ctx, cs, "obs_audio", map[string]any{
		"action":     "set_mute",
		"input_name": "Mic/Aux",
		"muted":      true,
	})

	// Toggle mute flips state on each call (non-idempotent)
	_, tog1 := callToolJSON[AudioOutput](t, ctx, cs, "obs_audio", map[string]any{
		"action":     "toggle_mute",
		"input_name": "Mic/Aux",
	})
	require.NotNil(t, tog1.Input)
	assert.False(t, tog1.Input.Muted)

	_, tog2 := callToolJSON[AudioOutput](t, ctx, cs, "obs_audio", map[string]any{
		"action":     "toggle_mute",
		"input_name": "Mic/Aux",
	})
	require.NotNil(t, tog2.Input)
	assert.True(t, tog2.Input.Muted)
}

func TestToolOBSStream(t *testing.T) {
	ctx := context.Background()
	allowConfirm := false
	_, cs, _ := setupMCPTest(t, func(_ context.Context, _ *mcpsdk.ElicitRequest) (*mcpsdk.ElicitResult, error) {
		if allowConfirm {
			return &mcpsdk.ElicitResult{Action: "accept", Content: map[string]any{"confirmed": true}}, nil
		}
		return &mcpsdk.ElicitResult{Action: "decline"}, nil
	})

	// Initial status
	_, st0 := callToolJSON[StreamOutput](t, ctx, cs, "obs_stream", map[string]any{"action": "status"})
	require.NotNil(t, st0.Status)
	assert.False(t, st0.Status.Active)

	// Start declined
	_, declOut := callToolJSON[StreamOutput](t, ctx, cs, "obs_stream", map[string]any{"action": "start"})
	assert.True(t, declOut.Cancelled)

	// Start confirmed
	allowConfirm = true
	_, startOut := callToolJSON[StreamOutput](t, ctx, cs, "obs_stream", map[string]any{"action": "start"})
	assert.False(t, startOut.Cancelled)

	_, st1 := callToolJSON[StreamOutput](t, ctx, cs, "obs_stream", map[string]any{"action": "status"})
	require.NotNil(t, st1.Status)
	assert.True(t, st1.Status.Active)

	// Stop confirmed
	_, stopOut := callToolJSON[StreamOutput](t, ctx, cs, "obs_stream", map[string]any{"action": "stop"})
	assert.False(t, stopOut.Cancelled)

	_, st2 := callToolJSON[StreamOutput](t, ctx, cs, "obs_stream", map[string]any{"action": "status"})
	require.NotNil(t, st2.Status)
	assert.False(t, st2.Status.Active)
}

func TestToolOBSRecord(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	_, st0 := callToolJSON[RecordOutput](t, ctx, cs, "obs_record", map[string]any{"action": "status"})
	require.NotNil(t, st0.Status)
	assert.False(t, st0.Status.Active)

	callToolJSON[RecordOutput](t, ctx, cs, "obs_record", map[string]any{"action": "start"})
	callToolJSON[RecordOutput](t, ctx, cs, "obs_record", map[string]any{"action": "pause"})

	_, paused := callToolJSON[RecordOutput](t, ctx, cs, "obs_record", map[string]any{"action": "status"})
	require.NotNil(t, paused.Status)
	assert.True(t, paused.Status.Active)
	assert.True(t, paused.Status.Paused)

	callToolJSON[RecordOutput](t, ctx, cs, "obs_record", map[string]any{"action": "resume"})
	callToolJSON[RecordOutput](t, ctx, cs, "obs_record", map[string]any{"action": "split"})

	_, stopped := callToolJSON[RecordOutput](t, ctx, cs, "obs_record", map[string]any{"action": "stop"})
	assert.Equal(t, "/recordings/session.mkv", stopped.OutputPath)

	_, stFinal := callToolJSON[RecordOutput](t, ctx, cs, "obs_record", map[string]any{"action": "status"})
	require.NotNil(t, stFinal.Status)
	assert.False(t, stFinal.Status.Active)
}

func TestToolOBSOutput(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	// Virtual cam
	_, vc0 := callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "virtual_cam_status"})
	require.NotNil(t, vc0.Active)
	assert.False(t, *vc0.Active)

	_, vc1 := callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "toggle_virtual_cam"})
	require.NotNil(t, vc1.Active)
	assert.True(t, *vc1.Active)

	// Replay buffer
	_, rb0 := callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "replay_status"})
	require.NotNil(t, rb0.Active)
	assert.False(t, *rb0.Active)

	_, rb1 := callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "toggle_replay"})
	require.NotNil(t, rb1.Active)
	assert.True(t, *rb1.Active)

	callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "save_replay"})
	_, last := callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "last_replay"})
	assert.Equal(t, "/recordings/replay-01.mp4", last.Path)

	// Transitions
	_, trs := callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "list_transitions"})
	assert.Equal(t, "Fade", trs.CurrentTransition)
	assert.Equal(t, 300, trs.DurationMs)
	assert.Len(t, trs.Transitions, 3)

	callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{
		"action":          "set_transition",
		"transition_name": "Slide",
		"duration_ms":     500,
	})
	_, trsAfter := callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "list_transitions"})
	assert.Equal(t, "Slide", trsAfter.CurrentTransition)
	assert.Equal(t, 500, trsAfter.DurationMs)

	callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "trigger_transition"})

	// Hotkeys
	_, hks := callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{"action": "list_hotkeys"})
	assert.Contains(t, hks.Hotkeys, "ReplayBuffer.Save")

	callToolJSON[OutputControlOutput](t, ctx, cs, "obs_output", map[string]any{
		"action":      "trigger_hotkey",
		"hotkey_name": "ReplayBuffer.Save",
	})
}

func TestToolOBSScreenshots(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	// Instant capture returns ImageContent + structured metadata
	capRes, capOut := callToolJSON[ScreenshotsOutput](t, ctx, cs, "obs_screenshots", map[string]any{
		"action":       "capture",
		"source_name":  "Gaming",
		"image_format": "png",
	})
	assert.Equal(t, "image/png", capOut.MimeType)
	assert.Greater(t, capOut.SizeBytes, 0)
	var sawImage bool
	for _, c := range capRes.Content {
		if img, ok := c.(*mcpsdk.ImageContent); ok {
			sawImage = true
			assert.Equal(t, "image/png", img.MIMEType)
			assert.NotEmpty(t, img.Data)
		}
	}
	assert.True(t, sawImage, "expected ImageContent in obs_screenshots capture result")

	// Create monitoring source, list, configure cadence, and remove
	_, created := callToolJSON[ScreenshotsOutput](t, ctx, cs, "obs_screenshots", map[string]any{
		"action":      "create_source",
		"name":        "game-mon",
		"source_name": "Gaming",
		"cadence_ms":  2000,
	})
	assert.Contains(t, created.ImageURL, "/screenshot/game-mon")

	_, listed := callToolJSON[ScreenshotsOutput](t, ctx, cs, "obs_screenshots", map[string]any{
		"action": "list_sources",
	})
	require.Len(t, listed.Sources, 1)
	assert.Equal(t, "game-mon", listed.Sources[0].Name)
	assert.Equal(t, 2000, listed.Sources[0].CadenceMs)

	callToolJSON[ScreenshotsOutput](t, ctx, cs, "obs_screenshots", map[string]any{
		"action":     "configure_cadence",
		"name":       "game-mon",
		"cadence_ms": 4000,
	})
	_, updated := callToolJSON[ScreenshotsOutput](t, ctx, cs, "obs_screenshots", map[string]any{
		"action": "list_sources",
	})
	require.Len(t, updated.Sources, 1)
	assert.Equal(t, 4000, updated.Sources[0].CadenceMs)

	callToolJSON[ScreenshotsOutput](t, ctx, cs, "obs_screenshots", map[string]any{
		"action": "remove_source",
		"name":   "game-mon",
	})
	_, empty := callToolJSON[ScreenshotsOutput](t, ctx, cs, "obs_screenshots", map[string]any{
		"action": "list_sources",
	})
	assert.Empty(t, empty.Sources)
}

func TestToolOBSPresets(t *testing.T) {
	ctx := context.Background()
	allowConfirm := false
	_, cs, _ := setupMCPTest(t, func(_ context.Context, _ *mcpsdk.ElicitRequest) (*mcpsdk.ElicitResult, error) {
		if allowConfirm {
			return &mcpsdk.ElicitResult{Action: "accept", Content: map[string]any{"confirmed": true}}, nil
		}
		return &mcpsdk.ElicitResult{Action: "decline"}, nil
	})

	// Save preset
	callToolJSON[PresetsOutput](t, ctx, cs, "obs_presets", map[string]any{
		"action":      "save",
		"preset_name": "cam-on",
		"scene_name":  "Gaming",
	})

	// List
	_, listed := callToolJSON[PresetsOutput](t, ctx, cs, "obs_presets", map[string]any{"action": "list"})
	require.Len(t, listed.Presets, 1)
	assert.Equal(t, "cam-on", listed.Presets[0].Name)

	// Get
	_, got := callToolJSON[PresetsOutput](t, ctx, cs, "obs_presets", map[string]any{
		"action":      "get",
		"preset_name": "cam-on",
	})
	require.NotNil(t, got.Preset)
	assert.Len(t, got.Preset.Sources, 2)

	// Apply
	_, applied := callToolJSON[PresetsOutput](t, ctx, cs, "obs_presets", map[string]any{
		"action":      "apply",
		"preset_name": "cam-on",
	})
	require.NotNil(t, applied.Preset)
	assert.Equal(t, "Gaming", applied.Preset.SceneName)

	// Rename
	callToolJSON[PresetsOutput](t, ctx, cs, "obs_presets", map[string]any{
		"action":      "rename",
		"preset_name": "cam-on",
		"new_name":    "cam-full",
	})

	// Delete declined -> stays
	_, declOut := callToolJSON[PresetsOutput](t, ctx, cs, "obs_presets", map[string]any{
		"action":      "delete",
		"preset_name": "cam-full",
	})
	assert.True(t, declOut.Cancelled)

	// Delete confirmed -> removed
	allowConfirm = true
	_, delOut := callToolJSON[PresetsOutput](t, ctx, cs, "obs_presets", map[string]any{
		"action":      "delete",
		"preset_name": "cam-full",
	})
	assert.False(t, delOut.Cancelled)

	_, afterList := callToolJSON[PresetsOutput](t, ctx, cs, "obs_presets", map[string]any{"action": "list"})
	assert.Empty(t, afterList.Presets)
}

func TestToolOBSAutomation(t *testing.T) {
	ctx := context.Background()
	allowConfirm := false
	_, cs, fake := setupMCPTest(t, func(_ context.Context, _ *mcpsdk.ElicitRequest) (*mcpsdk.ElicitResult, error) {
		if allowConfirm {
			return &mcpsdk.ElicitResult{Action: "accept", Content: map[string]any{"confirmed": true}}, nil
		}
		return &mcpsdk.ElicitResult{Action: "decline"}, nil
	})

	// Create manual rule
	_, created := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{
		"action":       "create",
		"name":         "go-brb",
		"description":  "Switch to BRB scene",
		"trigger_type": "manual",
		"actions": []map[string]any{
			{"type": "set_scene", "parameters": map[string]any{"scene_name": "BRB"}},
		},
	})
	require.NotNil(t, created.Rule)
	assert.Equal(t, "go-brb", created.Rule.Name)

	// List & Get
	_, listed := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{"action": "list"})
	require.Len(t, listed.Rules, 1)

	_, got := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{
		"action": "get",
		"name":   "go-brb",
	})
	require.NotNil(t, got.Rule)
	assert.True(t, got.Rule.Enabled)

	// Update, Disable, Enable
	_, updated := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{
		"action":      "update",
		"name":        "go-brb",
		"description": "Updated BRB macro",
		"priority":    5,
	})
	require.NotNil(t, updated.Rule)
	assert.Equal(t, "Updated BRB macro", updated.Rule.Description)
	assert.Equal(t, 5, updated.Rule.Priority)

	callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{"action": "disable", "name": "go-brb"})
	_, disabled := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{"action": "get", "name": "go-brb"})
	assert.False(t, disabled.Rule.Enabled)

	callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{"action": "enable", "name": "go-brb"})

	// Trigger synchronously
	_, trig := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{
		"action": "trigger",
		"name":   "go-brb",
	})
	require.NotNil(t, trig.Execution)
	assert.Equal(t, "completed", trig.Execution.Status)

	st, err := fake.GetOBSStatus(ctx)
	require.NoError(t, err)
	assert.Equal(t, "BRB", st.CurrentScene)

	// Executions history
	_, execs := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{
		"action": "executions",
		"name":   "go-brb",
	})
	assert.NotEmpty(t, execs.Executions)

	// Delete declined -> stays; Delete confirmed -> removed
	_, declOut := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{
		"action": "delete",
		"name":   "go-brb",
	})
	assert.True(t, declOut.Cancelled)

	allowConfirm = true
	_, delOut := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{
		"action": "delete",
		"name":   "go-brb",
	})
	assert.False(t, delOut.Cancelled)

	_, afterList := callToolJSON[AutomationOutput](t, ctx, cs, "obs_automation", map[string]any{"action": "list"})
	assert.Empty(t, afterList.Rules)
}

func TestToolOBSCanvases(t *testing.T) {
	ctx := context.Background()
	_, cs, fake := setupMCPTest(t, nil)

	_, out := callToolJSON[CanvasesOutput](t, ctx, cs, "obs_canvases", map[string]any{})
	assert.Equal(t, "default", out.Instance)
	require.Len(t, out.Canvases, 2)
	assert.Equal(t, "canvas-main-uuid", out.Canvases[0].UUID)
	assert.Equal(t, "canvas-vertical-uuid", out.Canvases[1].UUID)

	// Named instance targeting
	_, streamOut := callToolJSON[CanvasesOutput](t, ctx, cs, "obs_canvases", map[string]any{
		"instance": "stream-pc",
	})
	assert.Equal(t, "stream-pc", streamOut.Instance)
	require.Len(t, streamOut.Canvases, 2)

	// Disconnected OBS returns an error result cleanly
	fake.SetConnected(false)
	errRes, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name:      "obs_canvases",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	assert.True(t, errRes.IsError)
}
