package mcp

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/mcpapps"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// --- Structured Input / Output Types for Curated Direct Tools ---

type StatusInput struct {
	Instance string `json:"instance,omitempty" jsonschema:"Optional OBS instance name (omit for default; pass '*' for all instances)"`
}

type StatusOutput struct {
	DefaultInstance string          `json:"default_instance"`
	Instances       []obs.OBSStatus `json:"instances"`
}

type ScenesInput struct {
	Action     string `json:"action" jsonschema:"Action: list, get, switch, create, remove, preview, studio_mode"`
	Instance   string `json:"instance,omitempty" jsonschema:"Optional OBS instance name"`
	SceneName  string `json:"scene_name,omitempty" jsonschema:"Scene name (for get, switch, create, remove, preview)"`
	CanvasUUID string `json:"canvas_uuid,omitempty" jsonschema:"Optional OBS 30–33 canvas UUID (for list, create, remove)"`
	Enabled    *bool  `json:"enabled,omitempty" jsonschema:"Studio mode enabled state (for studio_mode)"`
}

type ScenesOutput struct {
	Instance       string     `json:"instance"`
	Action         string     `json:"action"`
	Scenes         []string   `json:"scenes,omitempty"`
	CurrentProgram string     `json:"current_program,omitempty"`
	CurrentPreview string     `json:"current_preview,omitempty"`
	StudioMode     *bool      `json:"studio_mode,omitempty"`
	Scene          *obs.Scene `json:"scene,omitempty"`
	Message        string     `json:"message"`
}

type AudioInput struct {
	Action    string   `json:"action" jsonschema:"Action: list, get, set_volume, set_mute, toggle_mute"`
	Instance  string   `json:"instance,omitempty" jsonschema:"Optional OBS instance name"`
	InputName string   `json:"input_name,omitempty" jsonschema:"Audio input name"`
	VolumeDB  *float64 `json:"volume_db,omitempty" jsonschema:"Volume in decibels (-100 to 0)"`
	VolumeMul *float64 `json:"volume_mul,omitempty" jsonschema:"Linear volume multiplier (0.0 to 1.0+)"`
	Muted     *bool    `json:"muted,omitempty" jsonschema:"Target mute state for set_mute"`
}

type AudioOutput struct {
	Instance string           `json:"instance"`
	Action   string           `json:"action"`
	Inputs   []obs.AudioInput `json:"inputs,omitempty"`
	Input    *obs.AudioInput  `json:"input,omitempty"`
	Message  string           `json:"message"`
}

type StreamInput struct {
	Action   string `json:"action" jsonschema:"Action: status, start, or stop"`
	Instance string `json:"instance,omitempty" jsonschema:"Optional OBS instance name"`
}

type StreamOutput struct {
	Instance  string               `json:"instance"`
	Action    string               `json:"action"`
	Status    *obs.StreamingStatus `json:"status,omitempty"`
	Cancelled bool                 `json:"cancelled,omitempty"`
	Message   string               `json:"message"`
}

type RecordInput struct {
	Action   string `json:"action" jsonschema:"Action: status, start, stop, pause, resume, or split"`
	Instance string `json:"instance,omitempty" jsonschema:"Optional OBS instance name"`
}

type RecordOutput struct {
	Instance   string               `json:"instance"`
	Action     string               `json:"action"`
	Status     *obs.RecordingStatus `json:"status,omitempty"`
	OutputPath string               `json:"output_path,omitempty"`
	Message    string               `json:"message"`
}

type OutputControlInput struct {
	Action         string `json:"action" jsonschema:"Action: virtual_cam_status, toggle_virtual_cam, replay_status, toggle_replay, save_replay, last_replay, list_transitions, set_transition, trigger_transition, list_hotkeys, trigger_hotkey"`
	Instance       string `json:"instance,omitempty" jsonschema:"Optional OBS instance name"`
	TransitionName string `json:"transition_name,omitempty" jsonschema:"Transition name for set_transition"`
	DurationMs     *int   `json:"duration_ms,omitempty" jsonschema:"Transition duration in ms for set_transition"`
	HotkeyName     string `json:"hotkey_name,omitempty" jsonschema:"Hotkey name for trigger_hotkey"`
}

type OutputControlOutput struct {
	Instance          string               `json:"instance"`
	Action            string               `json:"action"`
	Active            *bool                `json:"active,omitempty"`
	Path              string               `json:"path,omitempty"`
	Transitions       []obs.TransitionInfo `json:"transitions,omitempty"`
	CurrentTransition string               `json:"current_transition,omitempty"`
	DurationMs        int                  `json:"duration_ms,omitempty"`
	Hotkeys           []string             `json:"hotkeys,omitempty"`
	Message           string               `json:"message"`
}

type ScreenshotsInput struct {
	Action      string `json:"action" jsonschema:"Action: capture, list_sources, create_source, remove_source, configure_cadence"`
	Instance    string `json:"instance,omitempty" jsonschema:"Optional OBS instance name"`
	Name        string `json:"name,omitempty" jsonschema:"Monitoring source name"`
	SourceName  string `json:"source_name,omitempty" jsonschema:"OBS scene or source name to capture"`
	CadenceMs   int    `json:"cadence_ms,omitempty" jsonschema:"Capture interval in ms (default 5000)"`
	ImageFormat string `json:"image_format,omitempty" jsonschema:"Image format: png, jpg, or webp (default png)"`
	Width       int    `json:"width,omitempty" jsonschema:"Optional resize width"`
	Height      int    `json:"height,omitempty" jsonschema:"Optional resize height"`
	Quality     int    `json:"quality,omitempty" jsonschema:"Compression quality 1-100"`
}

type ScreenshotsOutput struct {
	Instance  string                      `json:"instance"`
	Action    string                      `json:"action"`
	Sources   []*storage.ScreenshotSource `json:"sources,omitempty"`
	MimeType  string                      `json:"mime_type,omitempty"`
	SizeBytes int                         `json:"size_bytes,omitempty"`
	ImageURL  string                      `json:"image_url,omitempty"`
	Message   string                      `json:"message"`
}

type PresetsInput struct {
	Action     string `json:"action" jsonschema:"Action: list, get, save, apply, rename, delete"`
	Instance   string `json:"instance,omitempty" jsonschema:"Optional OBS instance name"`
	PresetName string `json:"preset_name,omitempty" jsonschema:"Preset name"`
	NewName    string `json:"new_name,omitempty" jsonschema:"New preset name (for rename)"`
	SceneName  string `json:"scene_name,omitempty" jsonschema:"OBS scene name (for save or list filter)"`
}

type PresetsOutput struct {
	Instance  string                 `json:"instance"`
	Action    string                 `json:"action"`
	Presets   []*storage.ScenePreset `json:"presets,omitempty"`
	Preset    *storage.ScenePreset   `json:"preset,omitempty"`
	Cancelled bool                   `json:"cancelled,omitempty"`
	Message   string                 `json:"message"`
}

type AutomationInput struct {
	Action        string               `json:"action" jsonschema:"Action: list, get, create, update, delete, enable, disable, trigger, executions"`
	Instance      string               `json:"instance,omitempty" jsonschema:"OBS instance name (or '*' for any)"`
	Name          string               `json:"name,omitempty" jsonschema:"Automation rule name"`
	NewName       string               `json:"new_name,omitempty" jsonschema:"New rule name for update"`
	Description   string               `json:"description,omitempty" jsonschema:"Rule description"`
	TriggerType   string               `json:"trigger_type,omitempty" jsonschema:"event, schedule, or manual"`
	TriggerConfig map[string]any       `json:"trigger_config,omitempty" jsonschema:"Event type/filter or cron schedule"`
	Actions       []storage.RuleAction `json:"actions,omitempty" jsonschema:"Ordered action steps"`
	CooldownMs    int                  `json:"cooldown_ms,omitempty" jsonschema:"Cooldown between triggers in ms"`
	Priority      int                  `json:"priority,omitempty" jsonschema:"Higher priority runs first"`
	Enabled       *bool                `json:"enabled,omitempty" jsonschema:"Whether rule is enabled"`
	EnabledOnly   bool                 `json:"enabled_only,omitempty" jsonschema:"Filter list to enabled rules"`
	Async         bool                 `json:"async,omitempty" jsonschema:"Run trigger as durable MCP Task (returns taskId)"`
	Limit         int                  `json:"limit,omitempty" jsonschema:"Max executions to return"`
}

type AutomationOutput struct {
	Action     string                      `json:"action"`
	Rules      []*storage.AutomationRule   `json:"rules,omitempty"`
	Rule       *storage.AutomationRule     `json:"rule,omitempty"`
	Executions []storage.RuleExecution     `json:"executions,omitempty"`
	Execution  *automation.ExecutionResult `json:"execution,omitempty"`
	Task       *storage.MCPTask            `json:"task,omitempty"`
	Cancelled  bool                        `json:"cancelled,omitempty"`
	Message    string                      `json:"message"`
}

type CanvasesInput struct {
	Instance string `json:"instance,omitempty" jsonschema:"Optional OBS instance name"`
}

type CanvasesOutput struct {
	Instance string           `json:"instance"`
	Canvases []obs.CanvasInfo `json:"canvases"`
	Message  string           `json:"message"`
}

func (s *Server) directToolSpecs() []registeredTool {
	return []registeredTool{
		{
			name:  "obs_status",
			group: "core",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_status",
					Title:       "OBS Broadcast Status",
					Description: "Get live status, connection state, FPS/CPU telemetry, current scene, and stream/record state for one or all OBS instances.",
					Icons:       BrandIcons(),
					Meta:        mcpapps.ToolMeta(mcpapps.URIStatusDashboard),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Broadcast Status",
						ReadOnlyHint:    true,
						DestructiveHint: boolPtr(false),
						IdempotentHint:  true,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleStatus)
			},
		},
		{
			name:  "obs_scenes",
			group: "scenes",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_scenes",
					Title:       "OBS Scene & Studio Mode Control",
					Description: "List, inspect, switch, create, or remove OBS scenes (with optional OBS 30–33 canvas_uuid) and control Studio Mode preview staging.",
					Icons:       BrandIcons(),
					Meta:        mcpapps.ToolMeta(mcpapps.URIScenePreview),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Scene Control",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(true),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleScenes)
			},
		},
		{
			name:  "obs_audio",
			group: "audio",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_audio",
					Title:       "OBS Audio Mixer Control",
					Description: "List audio inputs, inspect volume/mute/monitor state, set volume in dB or multiplier, and mute/unmute inputs.",
					Icons:       BrandIcons(),
					Meta:        mcpapps.ToolMeta(mcpapps.URIAudioMixer),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Audio Mixer",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(false),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleAudio)
			},
		},
		{
			name:  "obs_stream",
			group: "core",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_stream",
					Title:       "OBS Live Stream Control",
					Description: "Check streaming status, start live broadcast, or stop live broadcast (elicits user confirmation before starting/stopping).",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Live Stream",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(true),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(true),
					},
				}, s.handleStream)
			},
		},
		{
			name:  "obs_record",
			group: "core",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_record",
					Title:       "OBS Recording Control",
					Description: "Check recording status, start/stop/pause/resume recording, or split the current recording file (OBS 30+).",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Recording",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(false),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleRecord)
			},
		},
		{
			name:  "obs_output",
			group: "core",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_output",
					Title:       "OBS Outputs, Transitions & Hotkeys",
					Description: "Control Virtual Camera, Replay Buffer, Scene Transitions (list/set/trigger), and OBS Hotkeys.",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Output Control",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(false),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleOutputControl)
			},
		},
		{
			name:  "obs_screenshots",
			group: "visual",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_screenshots",
					Title:       "OBS Visual Monitor & Screenshots",
					Description: "Capture an instant screenshot image of any OBS scene/source or manage periodic background screenshot monitoring sources.",
					Icons:       BrandIcons(),
					Meta:        mcpapps.ToolMeta(mcpapps.URIScreenshotGallery),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Visual Monitor",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(true),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleScreenshots)
			},
		},
		{
			name:  "obs_presets",
			group: "presets",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_presets",
					Title:       "OBS Scene Presets",
					Description: "Save, list, inspect, apply, rename, or delete named scene source-visibility presets (multi-instance scoped).",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Scene Presets",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(true),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handlePresets)
			},
		},
		{
			name:  "obs_automation",
			group: "automation",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_automation",
					Title:       "OBS Automation Rules & Macros",
					Description: "Create, manage, inspect, and trigger event-driven or cron-scheduled OBS automation rules (supports async durable MCP Tasks).",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Automation Rules",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(true),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleAutomation)
			},
		},
		{
			name:  "obs_canvases",
			group: "canvases",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_canvases",
					Title:       "OBS Multi-Canvas Inspector",
					Description: "List all OBS 30–33 canvases (main, vertical, custom) and their UUIDs for canvas-scoped scene management.",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Canvases",
						ReadOnlyHint:    true,
						DestructiveHint: boolPtr(false),
						IdempotentHint:  true,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleCanvases)
			},
		},
	}
}

func (s *Server) handleStatus(ctx context.Context, _ *mcpsdk.CallToolRequest, in StatusInput) (*mcpsdk.CallToolResult, StatusOutput, error) {
	start := time.Now()
	out := StatusOutput{DefaultInstance: s.obsMgr.DefaultInstance()}

	if in.Instance == "*" {
		for _, name := range s.obsMgr.Names() {
			if ctrl, _, err := s.obsMgr.Get(name); err == nil {
				if st, err := ctrl.GetOBSStatus(ctx); err == nil && st != nil {
					out.Instances = append(out.Instances, *st)
				}
			}
		}
	} else {
		ctrl, _, err := s.obsMgr.Get(in.Instance)
		if err != nil {
			return nil, StatusOutput{}, err
		}
		st, err := ctrl.GetOBSStatus(ctx)
		if err != nil {
			return nil, StatusOutput{}, err
		}
		out.Instances = []obs.OBSStatus{*st}
	}

	s.recordAction(in.Instance, "obs_status", "status", in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleScenes(ctx context.Context, req *mcpsdk.CallToolRequest, in ScenesInput) (*mcpsdk.CallToolResult, ScenesOutput, error) {
	start := time.Now()
	ctrl, inst, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
	if needsInput != nil {
		return needsInput, ScenesOutput{}, nil
	}
	if err != nil {
		return nil, ScenesOutput{}, err
	}

	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "list"
	}
	out := ScenesOutput{Instance: inst, Action: action}

	switch action {
	case "list":
		scenes, prog, prev, err := ctrl.GetSceneList(ctx, in.CanvasUUID)
		if err != nil {
			return nil, ScenesOutput{}, err
		}
		sm, _ := ctrl.GetStudioMode(ctx)
		out.Scenes = scenes
		out.CurrentProgram = prog
		out.CurrentPreview = prev
		out.StudioMode = &sm
		out.Message = fmt.Sprintf("Found %d scenes on %q (program: %s)", len(scenes), inst, prog)
	case "get":
		if in.SceneName == "" {
			return nil, ScenesOutput{}, fmt.Errorf("scene_name is required")
		}
		sc, err := ctrl.GetScene(ctx, in.SceneName)
		if err != nil {
			return nil, ScenesOutput{}, err
		}
		out.Scene = sc
		out.Message = fmt.Sprintf("Scene %q has %d sources", sc.Name, len(sc.Sources))
	case "switch":
		if in.SceneName == "" {
			return nil, ScenesOutput{}, fmt.Errorf("scene_name is required")
		}
		if err := ctrl.SetCurrentScene(ctx, in.SceneName); err != nil {
			return nil, ScenesOutput{}, err
		}
		out.CurrentProgram = in.SceneName
		out.Message = fmt.Sprintf("Switched program scene to %q", in.SceneName)
	case "create":
		if in.SceneName == "" {
			return nil, ScenesOutput{}, fmt.Errorf("scene_name is required")
		}
		if err := ctrl.CreateScene(ctx, in.SceneName, in.CanvasUUID); err != nil {
			return nil, ScenesOutput{}, err
		}
		out.Message = fmt.Sprintf("Created scene %q", in.SceneName)
	case "remove":
		if in.SceneName == "" {
			return nil, ScenesOutput{}, fmt.Errorf("scene_name is required")
		}
		ok, needsConfirm := s.ConfirmDestructive(req, "confirm_remove_scene", fmt.Sprintf("Permanently remove OBS scene %q on instance %q?", in.SceneName, inst))
		if needsConfirm != nil {
			return needsConfirm, ScenesOutput{}, nil
		}
		if !ok {
			out.Message = "Scene removal cancelled by user"
			return nil, out, nil
		}
		if err := ctrl.RemoveScene(ctx, in.SceneName, in.CanvasUUID); err != nil {
			return nil, ScenesOutput{}, err
		}
		out.Message = fmt.Sprintf("Removed scene %q", in.SceneName)
	case "preview":
		if in.SceneName == "" {
			prev, err := ctrl.GetPreviewScene(ctx)
			if err != nil {
				return nil, ScenesOutput{}, err
			}
			out.CurrentPreview = prev
			out.Message = fmt.Sprintf("Current preview scene: %q", prev)
		} else {
			if err := ctrl.SetPreviewScene(ctx, in.SceneName); err != nil {
				return nil, ScenesOutput{}, err
			}
			out.CurrentPreview = in.SceneName
			out.Message = fmt.Sprintf("Preview scene set to %q", in.SceneName)
		}
	case "studio_mode":
		if in.Enabled == nil {
			sm, err := ctrl.GetStudioMode(ctx)
			if err != nil {
				return nil, ScenesOutput{}, err
			}
			out.StudioMode = &sm
			out.Message = fmt.Sprintf("Studio mode enabled=%v", sm)
		} else {
			if err := ctrl.SetStudioMode(ctx, *in.Enabled); err != nil {
				return nil, ScenesOutput{}, err
			}
			out.StudioMode = in.Enabled
			out.Message = fmt.Sprintf("Studio mode set to %v", *in.Enabled)
		}
	default:
		return nil, ScenesOutput{}, fmt.Errorf("unknown scenes action %q", in.Action)
	}

	s.recordAction(inst, "obs_scenes", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleAudio(ctx context.Context, req *mcpsdk.CallToolRequest, in AudioInput) (*mcpsdk.CallToolResult, AudioOutput, error) {
	start := time.Now()
	ctrl, inst, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
	if needsInput != nil {
		return needsInput, AudioOutput{}, nil
	}
	if err != nil {
		return nil, AudioOutput{}, err
	}

	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "list"
	}
	out := AudioOutput{Instance: inst, Action: action}

	switch action {
	case "list":
		inputs, err := ctrl.ListAudioInputs(ctx)
		if err != nil {
			return nil, AudioOutput{}, err
		}
		out.Inputs = inputs
		out.Message = fmt.Sprintf("Found %d audio inputs on %q", len(inputs), inst)
	case "get":
		if in.InputName == "" {
			return nil, AudioOutput{}, fmt.Errorf("input_name is required")
		}
		mul, db, err := ctrl.GetInputVolume(ctx, in.InputName)
		if err != nil {
			return nil, AudioOutput{}, err
		}
		muted, _ := ctrl.GetInputMute(ctx, in.InputName)
		out.Input = &obs.AudioInput{
			Name:          in.InputName,
			VolumeMul:     mul,
			VolumeDB:      db,
			VolumePercent: obs.DBToSliderPercent(mul, db),
			Muted:         muted,
		}
		out.Message = fmt.Sprintf("%s: %.1f dB (muted=%v)", in.InputName, db, muted)
	case "set_volume":
		if in.InputName == "" || (in.VolumeDB == nil && in.VolumeMul == nil) {
			return nil, AudioOutput{}, fmt.Errorf("set_volume requires input_name and volume_db or volume_mul")
		}
		if err := ctrl.SetInputVolume(ctx, in.InputName, in.VolumeDB, in.VolumeMul); err != nil {
			return nil, AudioOutput{}, err
		}
		out.Message = fmt.Sprintf("Updated volume for %q", in.InputName)
	case "set_mute":
		if in.InputName == "" || in.Muted == nil {
			return nil, AudioOutput{}, fmt.Errorf("set_mute requires input_name and muted")
		}
		if err := ctrl.SetInputMute(ctx, in.InputName, *in.Muted); err != nil {
			return nil, AudioOutput{}, err
		}
		out.Message = fmt.Sprintf("Set mute=%v for %q", *in.Muted, in.InputName)
	case "toggle_mute":
		if in.InputName == "" {
			return nil, AudioOutput{}, fmt.Errorf("toggle_mute requires input_name")
		}
		muted, err := ctrl.ToggleInputMute(ctx, in.InputName)
		if err != nil {
			return nil, AudioOutput{}, err
		}
		out.Input = &obs.AudioInput{Name: in.InputName, Muted: muted}
		out.Message = fmt.Sprintf("Toggled %q mute -> %v", in.InputName, muted)
	default:
		return nil, AudioOutput{}, fmt.Errorf("unknown audio action %q", in.Action)
	}

	s.recordAction(inst, "obs_audio", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleStream(ctx context.Context, req *mcpsdk.CallToolRequest, in StreamInput) (*mcpsdk.CallToolResult, StreamOutput, error) {
	start := time.Now()
	ctrl, inst, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
	if needsInput != nil {
		return needsInput, StreamOutput{}, nil
	}
	if err != nil {
		return nil, StreamOutput{}, err
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "status"
	}
	out := StreamOutput{Instance: inst, Action: action}

	switch action {
	case "status":
		st, err := ctrl.GetStreamingStatus(ctx)
		if err != nil {
			return nil, StreamOutput{}, err
		}
		out.Status = st
		out.Message = fmt.Sprintf("Streaming active=%v (%s)", st.Active, st.Timecode)
	case "start":
		ok, needsConfirm := s.ConfirmDestructive(req, "confirm_start_stream", fmt.Sprintf("Start LIVE stream on OBS instance %q immediately?", inst))
		if needsConfirm != nil {
			return needsConfirm, StreamOutput{}, nil
		}
		if !ok {
			out.Cancelled = true
			out.Message = "Start stream cancelled by user"
			return nil, out, nil
		}
		if err := ctrl.StartStreaming(ctx); err != nil {
			return nil, StreamOutput{}, err
		}
		out.Message = fmt.Sprintf("Live stream started on %q", inst)
	case "stop":
		ok, needsConfirm := s.ConfirmDestructive(req, "confirm_stop_stream", fmt.Sprintf("Stop LIVE stream on OBS instance %q?", inst))
		if needsConfirm != nil {
			return needsConfirm, StreamOutput{}, nil
		}
		if !ok {
			out.Cancelled = true
			out.Message = "Stop stream cancelled by user"
			return nil, out, nil
		}
		if err := ctrl.StopStreaming(ctx); err != nil {
			return nil, StreamOutput{}, err
		}
		out.Message = fmt.Sprintf("Live stream stopped on %q", inst)
	default:
		return nil, StreamOutput{}, fmt.Errorf("unknown stream action %q", in.Action)
	}

	s.recordAction(inst, "obs_stream", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleRecord(ctx context.Context, req *mcpsdk.CallToolRequest, in RecordInput) (*mcpsdk.CallToolResult, RecordOutput, error) {
	start := time.Now()
	ctrl, inst, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
	if needsInput != nil {
		return needsInput, RecordOutput{}, nil
	}
	if err != nil {
		return nil, RecordOutput{}, err
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "status"
	}
	out := RecordOutput{Instance: inst, Action: action}

	switch action {
	case "status":
		st, err := ctrl.GetRecordingStatus(ctx)
		if err != nil {
			return nil, RecordOutput{}, err
		}
		out.Status = st
		out.Message = fmt.Sprintf("Recording active=%v paused=%v (%s)", st.Active, st.Paused, st.Timecode)
	case "start":
		if err := ctrl.StartRecording(ctx); err != nil {
			return nil, RecordOutput{}, err
		}
		out.Message = "Recording started"
	case "stop":
		path, err := ctrl.StopRecording(ctx)
		if err != nil {
			return nil, RecordOutput{}, err
		}
		out.OutputPath = path
		out.Message = fmt.Sprintf("Recording stopped: %s", path)
	case "pause":
		if err := ctrl.PauseRecording(ctx); err != nil {
			return nil, RecordOutput{}, err
		}
		out.Message = "Recording paused"
	case "resume":
		if err := ctrl.ResumeRecording(ctx); err != nil {
			return nil, RecordOutput{}, err
		}
		out.Message = "Recording resumed"
	case "split":
		if err := ctrl.SplitRecordFile(ctx); err != nil {
			return nil, RecordOutput{}, err
		}
		out.Message = "Recording file split triggered"
	default:
		return nil, RecordOutput{}, fmt.Errorf("unknown record action %q", in.Action)
	}

	s.recordAction(inst, "obs_record", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleOutputControl(ctx context.Context, req *mcpsdk.CallToolRequest, in OutputControlInput) (*mcpsdk.CallToolResult, OutputControlOutput, error) {
	start := time.Now()
	ctrl, inst, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
	if needsInput != nil {
		return needsInput, OutputControlOutput{}, nil
	}
	if err != nil {
		return nil, OutputControlOutput{}, err
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	out := OutputControlOutput{Instance: inst, Action: action}

	switch action {
	case "virtual_cam_status":
		v, err := ctrl.GetVirtualCamStatus(ctx)
		if err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Active = &v
		out.Message = fmt.Sprintf("Virtual camera active=%v", v)
	case "toggle_virtual_cam":
		v, err := ctrl.ToggleVirtualCam(ctx)
		if err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Active = &v
		out.Message = fmt.Sprintf("Virtual camera toggled -> %v", v)
	case "replay_status":
		v, err := ctrl.GetReplayBufferStatus(ctx)
		if err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Active = &v
		out.Message = fmt.Sprintf("Replay buffer active=%v", v)
	case "toggle_replay":
		v, err := ctrl.ToggleReplayBuffer(ctx)
		if err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Active = &v
		out.Message = fmt.Sprintf("Replay buffer toggled -> %v", v)
	case "save_replay":
		if err := ctrl.SaveReplayBuffer(ctx); err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Message = "Replay buffer saved"
	case "last_replay":
		p, err := ctrl.GetLastReplay(ctx)
		if err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Path = p
		out.Message = fmt.Sprintf("Last replay: %s", p)
	case "list_transitions":
		trs, cur, dur, err := ctrl.ListTransitions(ctx)
		if err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Transitions = trs
		out.CurrentTransition = cur
		out.DurationMs = dur
		out.Message = fmt.Sprintf("Found %d transitions (current: %s, %dms)", len(trs), cur, dur)
	case "set_transition":
		if err := ctrl.SetCurrentTransition(ctx, in.TransitionName, in.DurationMs); err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Message = "Updated scene transition"
	case "trigger_transition":
		if err := ctrl.TriggerTransition(ctx); err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Message = "Studio Mode transition triggered"
	case "list_hotkeys":
		hk, err := ctrl.ListHotkeys(ctx)
		if err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Hotkeys = hk
		out.Message = fmt.Sprintf("Found %d hotkeys", len(hk))
	case "trigger_hotkey":
		if in.HotkeyName == "" {
			return nil, OutputControlOutput{}, fmt.Errorf("hotkey_name is required")
		}
		if err := ctrl.TriggerHotkey(ctx, in.HotkeyName); err != nil {
			return nil, OutputControlOutput{}, err
		}
		out.Message = fmt.Sprintf("Triggered hotkey %q", in.HotkeyName)
	default:
		return nil, OutputControlOutput{}, fmt.Errorf("unknown output action %q", in.Action)
	}

	s.recordAction(inst, "obs_output", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleScreenshots(ctx context.Context, req *mcpsdk.CallToolRequest, in ScreenshotsInput) (*mcpsdk.CallToolResult, ScreenshotsOutput, error) {
	start := time.Now()
	inst := in.Instance
	if inst == "" {
		inst = s.obsMgr.DefaultInstance()
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "list_sources"
	}
	out := ScreenshotsOutput{Instance: inst, Action: action}

	switch action {
	case "capture":
		ctrl, canon, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
		if needsInput != nil {
			return needsInput, ScreenshotsOutput{}, nil
		}
		if err != nil {
			return nil, ScreenshotsOutput{}, err
		}
		if in.SourceName == "" {
			return nil, ScreenshotsOutput{}, fmt.Errorf("source_name is required for capture")
		}
		data, mime, err := ctrl.TakeScreenshot(ctx, obs.ScreenshotOptions{
			SourceName: in.SourceName,
			Format:     in.ImageFormat,
			Width:      in.Width,
			Height:     in.Height,
			Quality:    in.Quality,
		})
		if err != nil {
			return nil, ScreenshotsOutput{}, err
		}
		out.Instance = canon
		out.MimeType = mime
		out.SizeBytes = len(data)
		out.Message = fmt.Sprintf("Captured %d bytes (%s) from %q", len(data), mime, in.SourceName)
		s.recordAction(canon, "obs_screenshots", action, in, out, true, time.Since(start))

		// Return both image content (for multimodal LLMs!) and structured output.
		res := &mcpsdk.CallToolResult{
			Content: []mcpsdk.Content{
				&mcpsdk.TextContent{Text: out.Message},
				&mcpsdk.ImageContent{
					Data:     data,
					MIMEType: mime,
				},
			},
		}
		_ = base64.StdEncoding // keep clean raw bytes for ImageContent
		return res, out, nil

	case "list_sources":
		sources, err := s.db.ListScreenshotSources(ctx, in.Instance)
		if err != nil {
			return nil, ScreenshotsOutput{}, err
		}
		out.Sources = sources
		out.Message = fmt.Sprintf("Found %d screenshot sources", len(sources))
	case "create_source":
		if in.Name == "" || in.SourceName == "" {
			return nil, ScreenshotsOutput{}, fmt.Errorf("name and source_name are required")
		}
		src := storage.ScreenshotSource{
			Instance:    inst,
			Name:        in.Name,
			SourceName:  in.SourceName,
			CadenceMs:   in.CadenceMs,
			ImageFormat: in.ImageFormat,
			ImageWidth:  in.Width,
			ImageHeight: in.Height,
			Quality:     in.Quality,
			Enabled:     true,
		}
		id, err := s.db.CreateScreenshotSource(ctx, src)
		if err != nil {
			return nil, ScreenshotsOutput{}, err
		}
		src.ID = id
		if s.screenshotMgr != nil {
			_ = s.screenshotMgr.AddSource(&src)
		}
		out.ImageURL = fmt.Sprintf("%s/screenshot/%s", s.cfg.Web.BaseURL(), in.Name)
		out.Message = fmt.Sprintf("Created screenshot source %q -> %s", in.Name, out.ImageURL)
	case "remove_source":
		if in.Name == "" {
			return nil, ScreenshotsOutput{}, fmt.Errorf("name is required")
		}
		src, err := s.db.GetScreenshotSourceByName(ctx, inst, in.Name)
		if err != nil {
			return nil, ScreenshotsOutput{}, err
		}
		if s.screenshotMgr != nil {
			s.screenshotMgr.RemoveSource(src.ID)
		}
		if err := s.db.DeleteScreenshotSource(ctx, src.ID); err != nil {
			return nil, ScreenshotsOutput{}, err
		}
		out.Message = fmt.Sprintf("Removed screenshot source %q", in.Name)
	case "configure_cadence":
		if in.Name == "" || in.CadenceMs <= 0 {
			return nil, ScreenshotsOutput{}, fmt.Errorf("name and positive cadence_ms are required")
		}
		src, err := s.db.GetScreenshotSourceByName(ctx, inst, in.Name)
		if err != nil {
			return nil, ScreenshotsOutput{}, err
		}
		src.CadenceMs = in.CadenceMs
		if err := s.db.UpdateScreenshotSource(ctx, *src); err != nil {
			return nil, ScreenshotsOutput{}, err
		}
		if s.screenshotMgr != nil {
			_ = s.screenshotMgr.UpdateCadence(src.ID, in.CadenceMs)
		}
		out.Message = fmt.Sprintf("Updated %q cadence to %dms", in.Name, in.CadenceMs)
	default:
		return nil, ScreenshotsOutput{}, fmt.Errorf("unknown screenshots action %q", in.Action)
	}

	s.recordAction(inst, "obs_screenshots", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handlePresets(ctx context.Context, req *mcpsdk.CallToolRequest, in PresetsInput) (*mcpsdk.CallToolResult, PresetsOutput, error) {
	start := time.Now()
	inst := in.Instance
	if inst == "" {
		inst = s.obsMgr.DefaultInstance()
	}
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "list"
	}
	out := PresetsOutput{Instance: inst, Action: action}

	switch action {
	case "list":
		list, err := s.db.ListScenePresets(ctx, in.Instance, in.SceneName)
		if err != nil {
			return nil, PresetsOutput{}, err
		}
		out.Presets = list
		out.Message = fmt.Sprintf("Found %d scene presets", len(list))
	case "get":
		p, err := s.db.GetScenePreset(ctx, inst, in.PresetName)
		if err != nil {
			return nil, PresetsOutput{}, err
		}
		out.Preset = p
		out.Message = fmt.Sprintf("Preset %q (%s, %d sources)", p.Name, p.SceneName, len(p.Sources))
	case "save":
		ctrl, canon, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
		if needsInput != nil {
			return needsInput, PresetsOutput{}, nil
		}
		if err != nil {
			return nil, PresetsOutput{}, err
		}
		if in.PresetName == "" || in.SceneName == "" {
			return nil, PresetsOutput{}, fmt.Errorf("preset_name and scene_name are required")
		}
		states, err := ctrl.CaptureSceneState(ctx, in.SceneName)
		if err != nil {
			return nil, PresetsOutput{}, err
		}
		stored := make([]storage.SourceState, len(states))
		for i, st := range states {
			stored[i] = storage.SourceState{Name: st.Name, Visible: st.Visible, Settings: st.Settings}
		}
		_, err = s.db.CreateScenePreset(ctx, storage.ScenePreset{
			Instance:  canon,
			Name:      in.PresetName,
			SceneName: in.SceneName,
			Sources:   stored,
		})
		if err != nil {
			return nil, PresetsOutput{}, err
		}
		out.Message = fmt.Sprintf("Saved preset %q for scene %q (%d sources)", in.PresetName, in.SceneName, len(stored))
	case "apply":
		ctrl, canon, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
		if needsInput != nil {
			return needsInput, PresetsOutput{}, nil
		}
		if err != nil {
			return nil, PresetsOutput{}, err
		}
		p, err := s.db.GetScenePreset(ctx, canon, in.PresetName)
		if err != nil {
			return nil, PresetsOutput{}, err
		}
		states := make([]obs.SourceState, len(p.Sources))
		for i, st := range p.Sources {
			states[i] = obs.SourceState{Name: st.Name, Visible: st.Visible, Settings: st.Settings}
		}
		if err := ctrl.ApplyScenePreset(ctx, p.SceneName, states); err != nil {
			return nil, PresetsOutput{}, err
		}
		out.Preset = p
		out.Message = fmt.Sprintf("Applied preset %q to scene %q", p.Name, p.SceneName)
	case "rename":
		if err := s.db.RenameScenePreset(ctx, inst, in.PresetName, in.NewName); err != nil {
			return nil, PresetsOutput{}, err
		}
		out.Message = fmt.Sprintf("Renamed preset %q -> %q", in.PresetName, in.NewName)
	case "delete":
		ok, needsConfirm := s.ConfirmDestructive(req, "confirm_delete_preset", fmt.Sprintf("Delete scene preset %q on instance %q?", in.PresetName, inst))
		if needsConfirm != nil {
			return needsConfirm, PresetsOutput{}, nil
		}
		if !ok {
			out.Cancelled = true
			out.Message = "Preset deletion cancelled by user"
			return nil, out, nil
		}
		if err := s.db.DeleteScenePreset(ctx, inst, in.PresetName); err != nil {
			return nil, PresetsOutput{}, err
		}
		out.Message = fmt.Sprintf("Deleted preset %q", in.PresetName)
	default:
		return nil, PresetsOutput{}, fmt.Errorf("unknown presets action %q", in.Action)
	}

	s.recordAction(inst, "obs_presets", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleAutomation(ctx context.Context, req *mcpsdk.CallToolRequest, in AutomationInput) (*mcpsdk.CallToolResult, AutomationOutput, error) {
	start := time.Now()
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "list"
	}
	inst := in.Instance
	if inst == "" {
		inst = s.obsMgr.DefaultInstance()
	}
	out := AutomationOutput{Action: action}

	switch action {
	case "list":
		rules, err := s.db.ListAutomationRules(ctx, in.EnabledOnly)
		if err != nil {
			return nil, AutomationOutput{}, err
		}
		out.Rules = rules
		out.Message = fmt.Sprintf("Found %d automation rules", len(rules))
	case "get":
		r, err := s.db.GetAutomationRuleByName(ctx, in.Name)
		if err != nil {
			return nil, AutomationOutput{}, err
		}
		out.Rule = r
		out.Message = fmt.Sprintf("Rule %q (%s, enabled=%v)", r.Name, r.TriggerType, r.Enabled)
	case "create":
		if in.Name == "" || in.TriggerType == "" || len(in.Actions) == 0 {
			return nil, AutomationOutput{}, fmt.Errorf("create requires name, trigger_type, and at least one action")
		}
		if in.TriggerType == automation.TriggerTypeSchedule {
			sched, _ := in.TriggerConfig["schedule"].(string)
			if err := automation.ValidateCronExpression(sched); err != nil {
				return nil, AutomationOutput{}, err
			}
		}
		enabled := true
		if in.Enabled != nil {
			enabled = *in.Enabled
		}
		trigCfg := in.TriggerConfig
		if trigCfg == nil {
			trigCfg = map[string]any{}
		}
		rule := storage.AutomationRule{
			Instance:      inst,
			Name:          in.Name,
			Description:   in.Description,
			Enabled:       enabled,
			TriggerType:   in.TriggerType,
			TriggerConfig: trigCfg,
			Actions:       in.Actions,
			CooldownMs:    in.CooldownMs,
			Priority:      in.Priority,
		}
		id, err := s.db.CreateAutomationRule(ctx, rule)
		if err != nil {
			return nil, AutomationOutput{}, err
		}
		rule.ID = id
		if s.automation != nil {
			_ = s.automation.ReloadRules(ctx)
		}
		out.Rule = &rule
		out.Message = fmt.Sprintf("Created automation rule %q (id=%d)", rule.Name, id)
	case "update":
		existing, err := s.db.GetAutomationRuleByName(ctx, in.Name)
		if err != nil {
			return nil, AutomationOutput{}, err
		}
		if in.NewName != "" {
			existing.Name = in.NewName
		}
		if in.Description != "" {
			existing.Description = in.Description
		}
		if in.TriggerType != "" {
			existing.TriggerType = in.TriggerType
		}
		if in.TriggerConfig != nil {
			existing.TriggerConfig = in.TriggerConfig
		}
		if len(in.Actions) > 0 {
			existing.Actions = in.Actions
		}
		if in.CooldownMs > 0 {
			existing.CooldownMs = in.CooldownMs
		}
		if in.Priority != 0 {
			existing.Priority = in.Priority
		}
		if in.Enabled != nil {
			existing.Enabled = *in.Enabled
		}
		if err := s.db.UpdateAutomationRule(ctx, *existing); err != nil {
			return nil, AutomationOutput{}, err
		}
		if s.automation != nil {
			_ = s.automation.ReloadRules(ctx)
		}
		out.Rule = existing
		out.Message = fmt.Sprintf("Updated automation rule %q", existing.Name)
	case "delete":
		existing, err := s.db.GetAutomationRuleByName(ctx, in.Name)
		if err != nil {
			return nil, AutomationOutput{}, err
		}
		ok, needsConfirm := s.ConfirmDestructive(req, "confirm_delete_rule", fmt.Sprintf("Permanently delete automation rule %q?", in.Name))
		if needsConfirm != nil {
			return needsConfirm, AutomationOutput{}, nil
		}
		if !ok {
			out.Cancelled = true
			out.Message = "Automation rule deletion cancelled by user"
			return nil, out, nil
		}
		if err := s.db.DeleteAutomationRule(ctx, existing.ID); err != nil {
			return nil, AutomationOutput{}, err
		}
		if s.automation != nil {
			_ = s.automation.ReloadRules(ctx)
		}
		out.Message = fmt.Sprintf("Deleted automation rule %q", in.Name)
	case "enable", "disable":
		existing, err := s.db.GetAutomationRuleByName(ctx, in.Name)
		if err != nil {
			return nil, AutomationOutput{}, err
		}
		if err := s.db.SetAutomationRuleEnabled(ctx, existing.ID, action == "enable"); err != nil {
			return nil, AutomationOutput{}, err
		}
		if s.automation != nil {
			_ = s.automation.ReloadRules(ctx)
		}
		out.Message = fmt.Sprintf("Automation rule %q %sd", in.Name, action)
	case "trigger":
		if s.automation == nil {
			return nil, AutomationOutput{}, fmt.Errorf("automation engine unavailable")
		}
		rule, err := s.db.GetAutomationRuleByName(ctx, in.Name)
		if err != nil {
			return nil, AutomationOutput{}, err
		}
		// Run as a durable MCP Task if explicitly async OR if the rule contains a delay step.
		hasDelay := false
		for _, a := range rule.Actions {
			if a.Type == automation.ActionTypeDelay {
				hasDelay = true
				break
			}
		}
		if in.Async || hasDelay {
			task, err := s.tasks.StartTask("automation_rule", rule.Instance, map[string]any{"rule": rule.Name}, func(tctx context.Context, report func(float64, string)) (any, error) {
				return s.automation.ExecuteRuleByName(tctx, rule.Name, func(step, total int, actType string) {
					if total > 0 {
						report(float64(step)/float64(total), fmt.Sprintf("step %d/%d: %s", step, total, actType))
					}
				})
			})
			if err != nil {
				return nil, AutomationOutput{}, err
			}
			out.Task = task
			out.Message = fmt.Sprintf("Started durable MCP task %s for rule %q (poll via tasks/get or cancel via tasks/cancel)", task.ID, rule.Name)
		} else {
			res, err := s.automation.ExecuteRuleByName(ctx, rule.Name, nil)
			if err != nil {
				return nil, AutomationOutput{}, err
			}
			out.Execution = res
			out.Message = fmt.Sprintf("Triggered rule %q: status=%s (%dms)", rule.Name, res.Status, res.DurationMs)
		}
	case "executions":
		var ruleID int64
		if in.Name != "" {
			if r, err := s.db.GetAutomationRuleByName(ctx, in.Name); err == nil {
				ruleID = r.ID
			}
		}
		execs, err := s.db.ListRuleExecutions(ctx, ruleID, in.Limit)
		if err != nil {
			return nil, AutomationOutput{}, err
		}
		out.Executions = execs
		out.Message = fmt.Sprintf("Found %d rule executions", len(execs))
	default:
		return nil, AutomationOutput{}, fmt.Errorf("unknown automation action %q", in.Action)
	}

	s.recordAction(inst, "obs_automation", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleCanvases(ctx context.Context, req *mcpsdk.CallToolRequest, in CanvasesInput) (*mcpsdk.CallToolResult, CanvasesOutput, error) {
	start := time.Now()
	ctrl, inst, needsInput, err := s.resolveOBS(ctx, req, in.Instance)
	if needsInput != nil {
		return needsInput, CanvasesOutput{}, nil
	}
	if err != nil {
		return nil, CanvasesOutput{}, err
	}
	list, err := ctrl.GetCanvasList(ctx)
	if err != nil {
		return nil, CanvasesOutput{}, err
	}
	out := CanvasesOutput{
		Instance: inst,
		Canvases: list,
		Message:  fmt.Sprintf("Found %d canvases on %q", len(list), inst),
	}
	s.recordAction(inst, "obs_canvases", "list", in, out, true, time.Since(start))
	return nil, out, nil
}
