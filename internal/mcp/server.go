// Package mcp implements the bleeding-edge MCP 2026-07-28 server for agentic-obs v2,
// supporting stdio and Streamable HTTP transports, Hybrid Direct + Code Mode tools,
// MCP Apps (io.modelcontextprotocol/ui), Skills over MCP (SEP-2640), Tasks (SEP-2663),
// Form & URL Elicitation, Resource Subscriptions, Completions, and Server Cards.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"sync"
	"time"

	agenticobs "github.com/ironystock/agentic-obs/v2"
	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/buildinfo"
	"github.com/ironystock/agentic-obs/v2/internal/codemode"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/mcpapps"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/screenshot"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Options wires all dependencies into the v2 MCP Server.
type Options struct {
	Config        *config.Config
	OBSMgr        *obs.Manager
	DB            *storage.DB
	Automation    *automation.Engine
	ScreenshotMgr *screenshot.Manager
	AppBundleFS   fs.FS // Optional embedded Vite MCP Apps dist FS
	SkillsFS      fs.FS // Defaults to agenticobs.SkillsFS
	Logger        *slog.Logger
}

// Server wraps the official go-sdk MCP server and orchestrates tools, resources,
// prompts, completions, and bleeding-edge MCP extensions.
type Server struct {
	cfg           *config.Config
	obsMgr        *obs.Manager
	db            *storage.DB
	automation    *automation.Engine
	screenshotMgr *screenshot.Manager
	sandbox       *codemode.Sandbox
	appBundleFS   fs.FS
	skills        *SkillRegistry
	tasks         *TaskManager
	logger        *slog.Logger

	mcpServer *mcpsdk.Server

	toolMu      sync.RWMutex
	toolProfile config.ToolProfile
	toolGroups  config.ToolGroupConfig
	registered  map[string]bool
	groupTools  map[string][]string

	subMu         sync.RWMutex
	subscriptions map[string]int // uri -> refcount

	compCache *completionCache

	ctx      context.Context
	cancel   context.CancelFunc
	unsubBus func()
	wg       sync.WaitGroup
}

// NewServer constructs and initializes the v2 MCP Server.
func NewServer(opts Options) (*Server, error) {
	if opts.Config == nil {
		opts.Config = config.Default()
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.SkillsFS == nil {
		opts.SkillsFS = agenticobs.SkillsFS
	}

	skillsReg, err := LoadSkills(opts.SkillsFS)
	if err != nil {
		opts.Logger.Warn("failed to load embedded skills", "error", err)
		skillsReg = &SkillRegistry{}
	}

	s := &Server{
		cfg:           opts.Config,
		obsMgr:        opts.OBSMgr,
		db:            opts.DB,
		automation:    opts.Automation,
		screenshotMgr: opts.ScreenshotMgr,
		appBundleFS:   opts.AppBundleFS,
		skills:        skillsReg,
		tasks:         NewTaskManager(opts.DB, opts.Logger),
		logger:        opts.Logger.With("component", "mcp.server"),
		toolProfile:   opts.Config.MCP.ToolProfile,
		toolGroups:    opts.Config.MCP.ToolGroups,
		registered:    make(map[string]bool),
		groupTools:    make(map[string][]string),
		subscriptions: make(map[string]int),
		compCache:     newCompletionCache(5 * time.Second),
	}

	s.sandbox = codemode.NewSandbox(codemode.SandboxOptions{
		OBSMgr:     opts.OBSMgr,
		DB:         opts.DB,
		Automation: opts.Automation,
		Timeout:    time.Duration(opts.Config.MCP.CodeMode.TimeoutMs) * time.Millisecond,
		MaxCalls:   opts.Config.MCP.CodeMode.MaxCalls,
	})

	// Build MCP 2026-07-28 capabilities + official extensions.
	caps := &mcpsdk.ServerCapabilities{
		Tools:       &mcpsdk.ToolCapabilities{ListChanged: true},
		Resources:   &mcpsdk.ResourceCapabilities{Subscribe: true, ListChanged: true},
		Prompts:     &mcpsdk.PromptCapabilities{ListChanged: false},
		Completions: &mcpsdk.CompletionCapabilities{},
	}
	caps.AddExtension(mcpapps.ExtensionID, mcpapps.CapabilitySettings())
	caps.AddExtension(SkillsExtensionID, map[string]any{
		"count": len(s.skills.List()),
	})
	caps.AddExtension(TasksExtensionID, map[string]any{
		"durable": true,
		"methods": []string{"tasks/get", "tasks/list", "tasks/cancel"},
	})

	impl := &mcpsdk.Implementation{
		Name:       buildinfo.AppName,
		Title:      "agentic-obs — AI Broadcast Controller for OBS Studio",
		Version:    buildinfo.Version,
		WebsiteURL: "https://github.com/ironystock/agentic-obs",
		Icons:      BrandIcons(),
	}

	s.mcpServer = mcpsdk.NewServer(impl, &mcpsdk.ServerOptions{
		Instructions:       serverInstructions(),
		Logger:             s.logger,
		Capabilities:       caps,
		CompletionHandler:  s.handleCompletion,
		SubscribeHandler:   s.handleSubscribe,
		UnsubscribeHandler: s.handleUnsubscribe,
		SetCacheable: func(_ context.Context, req mcpsdk.Request, c *mcpsdk.Cacheable) {
			if c == nil {
				return
			}
			// Keep dynamic tools/list fresh (TTLMs=0); cache discovery & static prompt/skill catalogs.
			switch req.(type) {
			case *mcpsdk.ListToolsRequest:
				c.TTLMs = 0
			default:
				c.TTLMs = 10000
				c.CacheScope = "private"
			}
		},
	})

	// Register all MCP surfaces & bleeding-edge extensions.
	if err := s.registerSkillsExtension(); err != nil {
		return nil, fmt.Errorf("register skills extension: %w", err)
	}
	if err := s.registerTasksExtension(); err != nil {
		return nil, fmt.Errorf("register tasks extension: %w", err)
	}
	s.registerResources()
	s.registerPrompts()
	s.syncRegisteredTools()

	return s, nil
}

// SDKServer returns the underlying official go-sdk *mcp.Server (for tests and custom wiring).
func (s *Server) SDKServer() *mcpsdk.Server {
	return s.mcpServer
}

// Start begins background EventBus forwarding for MCP resource notifications.
func (s *Server) Start(parentCtx context.Context) {
	s.ctx, s.cancel = context.WithCancel(parentCtx)
	if s.obsMgr != nil && s.obsMgr.Bus() != nil {
		ch, unsub := s.obsMgr.Bus().Subscribe(128)
		s.unsubBus = unsub
		s.wg.Add(1)
		go s.eventBridgeLoop(ch)
	}
}

// Stop halts background notification forwarding and cancels running tasks.
func (s *Server) Stop() {
	if s.unsubBus != nil {
		s.unsubBus()
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.tasks.CancelAll()
	s.wg.Wait()
}

// RunStdio serves MCP over stdin/stdout until ctx is cancelled.
func (s *Server) RunStdio(ctx context.Context) error {
	return s.mcpServer.Run(ctx, &mcpsdk.StdioTransport{})
}

// StreamableHTTPHandler returns a spec-compliant MCP 2026-07-28 Streamable HTTP handler.
func (s *Server) StreamableHTTPHandler() http.Handler {
	return mcpsdk.NewStreamableHTTPHandler(
		func(_ *http.Request) *mcpsdk.Server {
			return s.mcpServer
		},
		&mcpsdk.StreamableHTTPOptions{
			Stateless:                    s.cfg.MCP.Stateless,
			Logger:                       s.logger,
			PropagateRequestCancellation: true,
			StreamKeepAlive:              25 * time.Second,
		},
	)
}

func (s *Server) eventBridgeLoop(ch <-chan obs.Event) {
	defer s.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			s.handleOBSEvent(ev)
		}
	}
}

func (s *Server) handleOBSEvent(ev obs.Event) {
	switch ev.Type {
	case obs.EventSceneChanged:
		if name, ok := ev.Data["scene_name"].(string); ok {
			uri := SceneURI(ev.Instance, name)
			s.notifyResourceUpdated(uri)
		}
	case obs.EventSceneCreated, obs.EventSceneRemoved:
		s.compCache.invalidateScenes()
		s.syncConcreteSceneResources()
	case obs.EventCanvasCreated, obs.EventCanvasRemoved, obs.EventCanvasNameChanged:
		if uuid, ok := ev.Data["canvas_uuid"].(string); ok {
			s.notifyResourceUpdated(CanvasURI(ev.Instance, uuid))
		}
	}
}

func (s *Server) notifyResourceUpdated(uri string) {
	if s.ctx == nil {
		return
	}
	s.subMu.RLock()
	subscribed := s.subscriptions[uri] > 0 || len(s.subscriptions) == 0
	s.subMu.RUnlock()
	if !subscribed {
		return
	}
	if err := s.mcpServer.ResourceUpdated(s.ctx, &mcpsdk.ResourceUpdatedNotificationParams{URI: uri}); err != nil {
		s.logger.Debug("resource updated notification skipped", "uri", uri, "error", err)
	}
}

func (s *Server) recordAction(instance, toolName, action string, input, output any, success bool, d time.Duration) {
	if s.db == nil {
		return
	}
	inBytes, _ := json.Marshal(input)
	outBytes, _ := json.Marshal(output)
	// Truncate huge payloads in audit log.
	inStr := truncateString(string(inBytes), 2048)
	outStr := truncateString(string(outBytes), 2048)
	_, _ = s.db.RecordAction(context.Background(), storage.ActionRecord{
		Instance:   instance,
		Action:     action,
		ToolName:   toolName,
		Input:      inStr,
		Output:     outStr,
		Success:    success,
		DurationMs: d.Milliseconds(),
	})
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "...(truncated)"
}

func serverInstructions() string {
	return `agentic-obs v2 controls one or more OBS Studio instances (v30–33+, obs-websocket v5.7+).
- Use direct tools (obs_status, obs_scenes, obs_audio, obs_stream, obs_record, obs_output, obs_screenshots, obs_presets, obs_automation, obs_canvases) for common actions, UI widgets (MCP Apps), and safety-gated broadcast controls.
- Use obs_search + obs_execute (Code Mode) for advanced OBS APIs (transforms, filters, media inputs, profiles, video settings, vendor plugins, multi-step batch layouts) with zero gaps.
- Call skills/list (io.modelcontextprotocol/skills) to load expert OBS workflow skills on demand.
- Long-running automation macros return durable task handles inspectable via tasks/get and tasks/cancel.`
}
