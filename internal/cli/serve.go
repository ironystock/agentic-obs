package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/buildinfo"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/mcp"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/screenshot"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	"github.com/ironystock/agentic-obs/v2/internal/web"
	"github.com/spf13/cobra"
)

type serveFlags struct {
	transport   string
	toolProfile string
	stateless   bool
	statelessOn bool
	webEnabled  bool
	webFlagSet  bool
	webAddr     string
	authToken   string
}

func bindServeFlags(cmd *cobra.Command, sf *serveFlags) {
	cmd.Flags().StringVar(&sf.transport, "transport", "", "MCP transport: stdio, http, or both")
	cmd.Flags().StringVar(&sf.toolProfile, "tool-profile", "", "Tool profile: hybrid, code, or direct")
	cmd.Flags().BoolVar(&sf.stateless, "stateless", false, "Run Streamable HTTP MCP in stateless mode")
	cmd.Flags().BoolVar(&sf.webEnabled, "web", true, "Enable embedded Web Dashboard & HTTP server")
	cmd.Flags().StringVar(&sf.webAddr, "web-addr", "", "Web HTTP bind address (e.g. 127.0.0.1:8765)")
	cmd.Flags().StringVar(&sf.authToken, "auth-token", "", "Optional Bearer token protecting /api/* and /mcp")
}

func newServeCmd(opts *GlobalOptions) *cobra.Command {
	sf := &serveFlags{}
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the MCP 2026-07-28 server and embedded Broadcast Control Room",
		RunE: func(cmd *cobra.Command, _ []string) error {
			sf.statelessOn = cmd.Flags().Changed("stateless")
			sf.webFlagSet = cmd.Flags().Changed("web")
			return runServe(cmd.Context(), opts, sf)
		},
	}
	bindServeFlags(cmd, sf)
	return cmd
}

func runServe(ctx context.Context, opts *GlobalOptions, sf *serveFlags) error {
	cfg, cfgPath, err := loadConfig(opts)
	if err != nil {
		return err
	}

	if sf.transport != "" {
		cfg.MCP.Transport = config.TransportMode(strings.ToLower(sf.transport))
	}
	if sf.toolProfile != "" {
		cfg.MCP.ToolProfile = config.ToolProfile(strings.ToLower(sf.toolProfile))
	}
	if sf.statelessOn {
		cfg.MCP.Stateless = sf.stateless
	}
	if sf.webFlagSet {
		cfg.Web.Enabled = sf.webEnabled
	}
	if sf.webAddr != "" {
		if err := applyHostPort(sf.webAddr, &cfg.Web.Host, &cfg.Web.Port); err != nil {
			return err
		}
	}
	if sf.authToken != "" {
		cfg.Web.AuthToken = sf.authToken
	}
	if cfg.MCP.Transport == config.TransportHTTP || cfg.MCP.Transport == config.TransportBoth {
		cfg.Web.Enabled = true
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	logger, closeLog, err := buildLogger(cfg.Log)
	if err != nil {
		return err
	}
	defer closeLog()

	logger.Info("starting agentic-obs",
		"version", buildinfo.Version,
		"transport", cfg.MCP.Transport,
		"tool_profile", cfg.MCP.ToolProfile,
		"instances", cfg.InstanceNames(),
	)

	// 1. Open SQLite runtime state DB once.
	db, err := storage.Open(ctx, storage.Options{Path: cfg.Storage.DBPath})
	if err != nil {
		return fmt.Errorf("open storage: %w", err)
	}
	defer func() { _ = db.Close() }()

	// 2. Start multi-instance OBS manager (non-fatal lazy background reconnect).
	bus := obs.NewEventBus()
	obsMgr := obs.NewManager(cfg.OBS, bus, logger)
	if err := obsMgr.Start(ctx); err != nil {
		return fmt.Errorf("start obs manager: %w", err)
	}
	defer func() { _ = obsMgr.Stop() }()

	// 3. Start automation engine.
	autoEng := automation.NewEngine(db, obsMgr, automation.Options{
		ExecutionRetention:     time.Duration(cfg.Automation.ExecutionRetentionDays) * 24 * time.Hour,
		RetentionSweepInterval: time.Duration(cfg.Automation.RetentionSweepMinutes) * time.Minute,
		EventBufferSize:        cfg.Automation.EventBufferSize,
		Logger:                 logger,
	})
	if err := autoEng.Start(ctx); err != nil {
		return fmt.Errorf("start automation engine: %w", err)
	}
	defer autoEng.Stop()

	// 4. Start screenshot manager.
	shotMgr := screenshot.NewManager(obsMgr, db, screenshot.Options{
		MaxScreenshotsPerSource: cfg.Storage.MaxScreenshotsPerSource,
		Logger:                  logger,
	})
	if err := shotMgr.Start(ctx); err != nil {
		return fmt.Errorf("start screenshot manager: %w", err)
	}
	defer shotMgr.Stop()

	// 5. Construct MCP 2026-07-28 server wired with embedded Vite MCP Apps bundles.
	mcpSrv, err := mcp.NewServer(mcp.Options{
		Config:        cfg,
		OBSMgr:        obsMgr,
		DB:            db,
		Automation:    autoEng,
		ScreenshotMgr: shotMgr,
		AppBundleFS:   web.AppsFS(),
		Logger:        logger,
	})
	if err != nil {
		return fmt.Errorf("init mcp server: %w", err)
	}
	mcpSrv.Start(ctx)
	defer mcpSrv.Stop()

	// 6. Start embedded HTTP server (Web Dashboard + REST/SSE + /mcp + Server Card + /setup).
	var webSrv *web.Server
	if cfg.Web.Enabled {
		webSrv = web.NewServer(web.Options{
			Config:     cfg,
			ConfigPath: cfgPath,
			Secrets:    opts.Secrets,
			OBSMgr:     obsMgr,
			DB:         db,
			Automation: autoEng,
			MCPServer:  mcpSrv,
			Logger:     logger,
		})
		if err := webSrv.Start(ctx); err != nil {
			if cfg.MCP.Transport == config.TransportHTTP || cfg.MCP.Transport == config.TransportBoth {
				return fmt.Errorf("start http server (required for %s transport): %w", cfg.MCP.Transport, err)
			}
			logger.Warn("web dashboard unavailable (continuing stdio MCP)", "addr", cfg.Web.Addr(), "error", err)
		} else {
			defer func() {
				shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = webSrv.Stop(shutCtx)
			}()
		}
	}

	// 7. Serve requested MCP transport until ctx cancellation or EOF.
	switch cfg.MCP.Transport {
	case config.TransportHTTP:
		logger.Info("serving MCP over Streamable HTTP", "endpoint", cfg.Web.BaseURL()+"/mcp")
		<-ctx.Done()
		return nil
	case config.TransportBoth:
		logger.Info("serving MCP over stdio + Streamable HTTP", "endpoint", cfg.Web.BaseURL()+"/mcp")
		return mcpSrv.RunStdio(ctx)
	default:
		return mcpSrv.RunStdio(ctx)
	}
}
