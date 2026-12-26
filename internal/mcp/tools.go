package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ToolGroupOrder lists all toggleable tool groups in display order.
var ToolGroupOrder = []string{
	"core", "scenes", "audio", "visual", "presets", "automation", "canvases", "code_mode",
}

type registeredTool struct {
	name     string
	group    string
	register func()
}

// syncRegisteredTools adds or removes tools dynamically on s.mcpServer based on
// toolProfile and toolGroups. go-sdk automatically emits notifications/tools/list_changed.
func (s *Server) syncRegisteredTools() {
	s.toolMu.Lock()
	defer s.toolMu.Unlock()

	desired := make(map[string]registeredTool)
	add := func(rt registeredTool) {
		desired[rt.name] = rt
	}

	// Meta tools are always enabled.
	for _, rt := range s.metaToolSpecs() {
		add(rt)
	}

	tg := s.toolGroups
	profile := s.toolProfile

	// In `code` profile, register Code Mode + UI entrypoints (status/scenes/audio/screenshots).
	// In `direct` profile, register all direct domain tools without Code Mode.
	// In `hybrid` profile (default), register both!
	if profile != config.ToolProfileDirect && tg.CodeMode {
		for _, rt := range s.codeModeToolSpecs() {
			add(rt)
		}
	}

	for _, rt := range s.directToolSpecs() {
		if profile == config.ToolProfileCode {
			// Keep the 4 MCP App UI entrypoints available even in compact code profile.
			if rt.name == "obs_status" || rt.name == "obs_scenes" || rt.name == "obs_audio" || rt.name == "obs_screenshots" {
				if isGroupEnabled(tg, rt.group) {
					add(rt)
				}
			}
			continue
		}
		if isGroupEnabled(tg, rt.group) {
			add(rt)
		}
	}

	// Remove tools no longer desired.
	var toRemove []string
	for name := range s.registered {
		if _, keep := desired[name]; !keep {
			toRemove = append(toRemove, name)
		}
	}
	if len(toRemove) > 0 {
		s.mcpServer.RemoveTools(toRemove...)
		for _, name := range toRemove {
			delete(s.registered, name)
		}
	}

	// Add newly enabled tools.
	for name, spec := range desired {
		if !s.registered[name] {
			spec.register()
			s.registered[name] = true
		}
	}
}

// RegisteredToolNames returns the sorted list of currently active MCP tool names.
func (s *Server) RegisteredToolNames() []string {
	s.toolMu.RLock()
	defer s.toolMu.RUnlock()
	names := make([]string, 0, len(s.registered))
	for n := range s.registered {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// SetToolGroup toggles a tool group at runtime, dynamically mutating the MCP server's tool list.
func (s *Server) SetToolGroup(group string, enabled bool) error {
	s.toolMu.Lock()
	switch strings.ToLower(group) {
	case "core":
		s.toolGroups.Core = enabled
	case "scenes":
		s.toolGroups.Scenes = enabled
	case "audio":
		s.toolGroups.Audio = enabled
	case "visual":
		s.toolGroups.Visual = enabled
	case "presets":
		s.toolGroups.Presets = enabled
	case "automation":
		s.toolGroups.Automation = enabled
	case "canvases":
		s.toolGroups.Canvases = enabled
	case "code_mode":
		s.toolGroups.CodeMode = enabled
	default:
		s.toolMu.Unlock()
		return fmt.Errorf("unknown tool group %q (valid: %v)", group, ToolGroupOrder)
	}
	s.toolMu.Unlock()

	s.syncRegisteredTools()
	return nil
}

// SetToolProfile switches between hybrid, code, and direct tool profiles at runtime.
func (s *Server) SetToolProfile(profile config.ToolProfile) error {
	switch profile {
	case config.ToolProfileHybrid, config.ToolProfileCode, config.ToolProfileDirect:
	default:
		return fmt.Errorf("invalid tool profile %q (valid: hybrid, code, direct)", profile)
	}
	s.toolMu.Lock()
	s.toolProfile = profile
	s.toolMu.Unlock()
	s.syncRegisteredTools()
	return nil
}

func isGroupEnabled(tg config.ToolGroupConfig, group string) bool {
	switch group {
	case "core":
		return tg.Core
	case "scenes":
		return tg.Scenes
	case "audio":
		return tg.Audio
	case "visual":
		return tg.Visual
	case "presets":
		return tg.Presets
	case "automation":
		return tg.Automation
	case "canvases":
		return tg.Canvases
	case "code_mode":
		return tg.CodeMode
	default:
		return true
	}
}

func boolPtr(v bool) *bool { return &v }

// resolveOBS retrieves the target OBS controller, and if disconnected attempts SEP-2322
// URL-mode elicitation so credentials can be entered securely via local /setup.
func (s *Server) resolveOBS(_ context.Context, req *mcpsdk.CallToolRequest, instance string) (obs.Controller, string, *mcpsdk.CallToolResult, error) {
	if s.obsMgr == nil {
		return nil, "", nil, fmt.Errorf("OBS manager not initialized")
	}
	ctrl, name, err := s.obsMgr.Get(instance)
	if err != nil {
		return nil, "", nil, err
	}
	if !ctrl.IsConnected() {
		if needsInput := s.CheckURLSetupElicitation(req, name); needsInput != nil {
			return nil, name, needsInput, nil
		}
		return nil, name, nil, fmt.Errorf("OBS instance %q is not connected (state=%s). Start OBS with WebSocket enabled or open %s/setup", name, ctrl.State(), s.cfg.Web.BaseURL())
	}
	return ctrl, name, nil, nil
}

// --- Meta Tools ---

type ToolGroupsInput struct {
	Action  string `json:"action" jsonschema:"Action: get, set_group, or set_profile"`
	Group   string `json:"group,omitempty" jsonschema:"Tool group name (core, scenes, audio, visual, presets, automation, canvases, code_mode)"`
	Enabled *bool  `json:"enabled,omitempty" jsonschema:"Enable or disable the tool group"`
	Profile string `json:"profile,omitempty" jsonschema:"Tool profile: hybrid, code, or direct"`
}

type ToolGroupsOutput struct {
	Profile         string          `json:"profile"`
	Groups          map[string]bool `json:"groups"`
	RegisteredTools []string        `json:"registered_tools"`
	Message         string          `json:"message"`
}

type HelpInput struct {
	Topic string `json:"topic,omitempty" jsonschema:"Topic: overview, tools, codemode, extensions, multi-instance, or a specific tool name"`
}

type HelpOutput struct {
	Topic   string `json:"topic"`
	Content string `json:"content"`
}

func (s *Server) metaToolSpecs() []registeredTool {
	return []registeredTool{
		{
			name:  "obs_tool_groups",
			group: "meta",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_tool_groups",
					Title:       "Manage Tool Groups & Profile",
					Description: "Inspect or dynamically toggle OBS tool groups and switch between hybrid, code, and direct tool profiles (emits tools/list_changed).",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "Manage Tool Groups",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(false),
						IdempotentHint:  true,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleToolGroups)
			},
		},
		{
			name:  "obs_help",
			group: "meta",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_help",
					Title:       "agentic-obs Help",
					Description: "Get guidance on agentic-obs v2 tools, Code Mode scripting, MCP Apps, Skills over MCP, Tasks, and multi-instance OBS setups.",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "OBS Help",
						ReadOnlyHint:    true,
						DestructiveHint: boolPtr(false),
						IdempotentHint:  true,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleHelp)
			},
		},
	}
}

func (s *Server) handleToolGroups(_ context.Context, _ *mcpsdk.CallToolRequest, in ToolGroupsInput) (*mcpsdk.CallToolResult, ToolGroupsOutput, error) {
	start := time.Now()
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		action = "get"
	}

	msg := "Current tool configuration"
	switch action {
	case "get":
	case "set_group":
		if in.Group == "" || in.Enabled == nil {
			return nil, ToolGroupsOutput{}, fmt.Errorf("set_group requires 'group' and 'enabled'")
		}
		if err := s.SetToolGroup(in.Group, *in.Enabled); err != nil {
			return nil, ToolGroupsOutput{}, err
		}
		msg = fmt.Sprintf("Tool group %q set to %v (tools/list_changed emitted)", in.Group, *in.Enabled)
	case "set_profile":
		if in.Profile == "" {
			return nil, ToolGroupsOutput{}, fmt.Errorf("set_profile requires 'profile'")
		}
		if err := s.SetToolProfile(config.ToolProfile(strings.ToLower(in.Profile))); err != nil {
			return nil, ToolGroupsOutput{}, err
		}
		msg = fmt.Sprintf("Tool profile switched to %q (tools/list_changed emitted)", in.Profile)
	default:
		return nil, ToolGroupsOutput{}, fmt.Errorf("unknown action %q (expected get, set_group, set_profile)", in.Action)
	}

	s.toolMu.RLock()
	tg := s.toolGroups
	prof := string(s.toolProfile)
	s.toolMu.RUnlock()

	out := ToolGroupsOutput{
		Profile: prof,
		Groups: map[string]bool{
			"core":       tg.Core,
			"scenes":     tg.Scenes,
			"audio":      tg.Audio,
			"visual":     tg.Visual,
			"presets":    tg.Presets,
			"automation": tg.Automation,
			"canvases":   tg.Canvases,
			"code_mode":  tg.CodeMode,
		},
		RegisteredTools: s.RegisteredToolNames(),
		Message:         msg,
	}
	s.recordAction(s.cfg.OBS.DefaultInstance, "obs_tool_groups", action, in, out, true, time.Since(start))
	return nil, out, nil
}

func (s *Server) handleHelp(_ context.Context, _ *mcpsdk.CallToolRequest, in HelpInput) (*mcpsdk.CallToolResult, HelpOutput, error) {
	topic := strings.ToLower(strings.TrimSpace(in.Topic))
	if topic == "" {
		topic = "overview"
	}
	var content string
	switch topic {
	case "codemode", "code_mode", "code":
		content = `# Code Mode (obs_search + obs_execute)
Use obs_search(query, category?) to discover any of the ~140+ obs-websocket v5.7+ requests (transforms, filters, media inputs, video settings, profiles, deinterlace, vendor plugins) plus agentic-obs helpers.
Use obs_execute(code, instance?, dry_run?) to run sandboxed JS with obs.call(), obs.batch(), obs.presets.*, obs.automation.*, and console.log(). Destructive calls still enforce Form Elicitation.`
	case "extensions":
		content = `# MCP 2026-07-28 & Extensions
- Streamable HTTP (/mcp) + stdio transports
- MCP Apps (io.modelcontextprotocol/ui): 4 inline HTML widgets bound to obs_status, obs_scenes, obs_audio, obs_screenshots
- Skills over MCP (io.modelcontextprotocol/skills): call skills/list then read skill://{name}/SKILL.md
- Durable Tasks (io.modelcontextprotocol/tasks): async automation triggers return taskId; poll via tasks/get or abort via tasks/cancel
- Form + URL Elicitation: destructive confirms + secure local /setup credential entry
- Server Card: GET /.well-known/mcp/server-card.json`
	case "multi-instance":
		content = fmt.Sprintf(`# Multi-Instance OBS
Configured instances: %v (default: %q).
Pass optional "instance" to any tool or obs_execute call; omit it to target the default instance.
Resource URIs use obs://{instance}/scene/{name}, obs://{instance}/preset/{name}, obs://{instance}/screenshot/{name}, obs://{instance}/canvas/{uuid}.`,
			s.obsMgr.Names(), s.obsMgr.DefaultInstance())
	default:
		content = fmt.Sprintf(`# agentic-obs v2
Active profile: %s | Active tools (%d): %s
Topics: overview, codemode, extensions, multi-instance`,
			s.cfg.MCP.ToolProfile, len(s.RegisteredToolNames()), strings.Join(s.RegisteredToolNames(), ", "))
	}
	return nil, HelpOutput{Topic: topic, Content: content}, nil
}
