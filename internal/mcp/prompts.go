package mcp

import (
	"context"
	"fmt"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type promptSpec struct {
	name        string
	title       string
	description string
	args        []*mcpsdk.PromptArgument
	build       func(args map[string]string) string
}

func (s *Server) registerPrompts() {
	specs := []promptSpec{
		{
			name:        "stream-launch",
			title:       "Pre-Stream Flight Check",
			description: "Verify OBS connection, audio levels, scene layout, canvas outputs, and confirm before going live.",
			args:        []*mcpsdk.PromptArgument{{Name: "instance", Description: "OBS instance name (optional)"}},
			build: func(a map[string]string) string {
				return fmt.Sprintf("Run a pre-stream flight check on OBS instance %q: call obs_status, obs_scenes(action=list), obs_audio(action=list), and obs_canvases. Verify mic is unmuted and scene is staged, then ask before calling obs_stream(action=start).", orDefault(a["instance"], "default"))
			},
		},
		{
			name:        "stream-teardown",
			title:       "Post-Stream Clean Teardown",
			description: "Switch to Ending/Offline scene, stop live stream and recording safely, and summarize session health.",
			args:        []*mcpsdk.PromptArgument{{Name: "instance", Description: "OBS instance name (optional)"}},
			build: func(a map[string]string) string {
				return fmt.Sprintf("Perform a safe stream teardown on OBS instance %q: switch to the Ending/Offline scene FIRST using obs_scenes(action=switch), then stop streaming (obs_stream action=stop) and recording (obs_record action=stop), and report final stats.", orDefault(a["instance"], "default"))
			},
		},
		{
			name:        "audio-check",
			title:       "Broadcast Audio Check",
			description: "Audit all audio inputs, dB levels, mute states, and monitor types.",
			args:        []*mcpsdk.PromptArgument{{Name: "instance", Description: "OBS instance name (optional)"}},
			build: func(a map[string]string) string {
				return fmt.Sprintf("Inspect all audio channels on OBS instance %q via obs_audio(action=list). Flag muted mics, clipping channels (> -1 dB), or unbalanced desktop vs voice levels, and propose dB adjustments.", orDefault(a["instance"], "default"))
			},
		},
		{
			name:        "visual-check",
			title:       "AI Visual Layout Check",
			description: "Capture a fresh screenshot of a scene/source and inspect it for framing, overlap, or black-screen issues.",
			args: []*mcpsdk.PromptArgument{
				{Name: "scene_name", Description: "Scene or source to capture", Required: true},
				{Name: "instance", Description: "OBS instance name (optional)"},
			},
			build: func(a map[string]string) string {
				return fmt.Sprintf("Call obs_screenshots(action=capture, source_name=%q, instance=%q) to inspect the live frame for black screens, clipped overlays, or framing issues.", a["scene_name"], orDefault(a["instance"], "default"))
			},
		},
		{
			name:        "health-check",
			title:       "Broadcast Health Diagnostic",
			description: "Check FPS, render/output dropped frames, CPU/RAM usage, and all OBS instances.",
			build: func(_ map[string]string) string {
				return "Call obs_status(instance='*') and obs_automation(action=executions, limit=10) to perform a complete health audit across all configured OBS instances."
			},
		},
		{
			name:        "scene-designer",
			title:       "Code Mode Scene Designer",
			description: "Design and compose multi-source OBS layouts, transforms, crops, and filters in a single Code Mode script.",
			args: []*mcpsdk.PromptArgument{
				{Name: "scene_name", Description: "Target scene name", Required: true},
				{Name: "goal", Description: "Layout description (e.g. 2-cam podcast with lower third)"},
			},
			build: func(a map[string]string) string {
				return fmt.Sprintf("Design scene %q (%s). Use obs_search for CreateInput, SetSceneItemTransform, and CreateSourceFilter, then run ONE clean obs_execute script using obs.batch() to build and position everything accurately.", a["scene_name"], a["goal"])
			},
		},
		{
			name:        "studio-mode",
			title:       "Studio Mode Broadcast Director",
			description: "Enable Studio Mode, stage a preview scene, configure transition, and cut/fade to program.",
			args:        []*mcpsdk.PromptArgument{{Name: "scene_name", Description: "Scene to stage in preview"}},
			build: func(a map[string]string) string {
				return fmt.Sprintf("Enable Studio Mode via obs_scenes(action=studio_mode, enabled=true), stage %q in preview (action=preview), inspect transitions with obs_output(action=list_transitions), and await cue to call obs_output(action=trigger_transition).", a["scene_name"])
			},
		},
		{
			name:        "automation-setup",
			title:       "Automation Rule Builder",
			description: "Design, test, and monitor event-triggered or cron-scheduled OBS automation rules.",
			args: []*mcpsdk.PromptArgument{
				{Name: "trigger_type", Description: "event, schedule, or manual"},
			},
			build: func(a map[string]string) string {
				return fmt.Sprintf("Help the user build a %q automation rule using obs_automation(action=create). Verify target scenes/inputs first, set sensible cooldown_ms, and test with obs_automation(action=trigger, async=true).", orDefault(a["trigger_type"], "event"))
			},
		},
		{
			name:        "preset-switcher",
			title:       "Scene Preset Manager",
			description: "List saved scene presets and apply or snapshot a layout.",
			args:        []*mcpsdk.PromptArgument{{Name: "preset_name", Description: "Optional preset to apply"}},
			build: func(a map[string]string) string {
				if a["preset_name"] != "" {
					return fmt.Sprintf("Inspect preset %q with obs_presets(action=get) and apply it with obs_presets(action=apply).", a["preset_name"])
				}
				return "List all saved presets via obs_presets(action=list) and help the user apply or snapshot a scene preset."
			},
		},
		{
			name:        "code-mode-studio",
			title:       "Advanced OBS Scripting (Code Mode)",
			description: "Explore all ~140+ obs-websocket v5.7+ APIs and run dry-run verified sandbox scripts.",
			args:        []*mcpsdk.PromptArgument{{Name: "task", Description: "What to automate in OBS", Required: true}},
			build: func(a map[string]string) string {
				return fmt.Sprintf("Use obs_search to discover the exact obs-websocket v5.7+ requests needed for: %s. Preview the script with obs_execute(dry_run=true) first, then run it live.", a["task"])
			},
		},
	}

	for _, sp := range specs {
		spec := sp
		s.mcpServer.AddPrompt(&mcpsdk.Prompt{
			Name:        spec.name,
			Title:       spec.title,
			Description: spec.description,
			Arguments:   spec.args,
			Icons:       BrandIcons(),
		}, func(_ context.Context, req *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
			text := spec.build(req.Params.Arguments)
			return &mcpsdk.GetPromptResult{
				Description: spec.description,
				Messages: []*mcpsdk.PromptMessage{
					{
						Role:    "user",
						Content: &mcpsdk.TextContent{Text: text},
					},
				},
			}, nil
		})
	}
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
