// Package cli wires the Cobra + Charm Fang v2 command tree for agentic-obs v2.
package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	fang "charm.land/fang/v2"
	"github.com/ironystock/agentic-obs/v2/internal/buildinfo"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/spf13/cobra"
)

// GlobalOptions holds persistent flags shared across subcommands.
type GlobalOptions struct {
	ConfigPath string
	LogLevel   string
	LogFormat  string
	Secrets    config.SecretStore
}

// Execute runs the root Cobra command styled with Charm Fang v2.
func Execute(ctx context.Context) error {
	root := NewRootCmd(&GlobalOptions{Secrets: config.OSKeyringStore{}})
	return fang.Execute(
		ctx,
		root,
		fang.WithVersion(buildinfo.Version),
		fang.WithCommit(buildinfo.Commit),
		fang.WithNotifySignal(os.Interrupt, syscall.SIGTERM),
	)
}

// NewRootCmd constructs the complete v2 command hierarchy.
// Invoking bare `agentic-obs` runs `serve` directly for effortless MCP client integration.
func NewRootCmd(opts *GlobalOptions) *cobra.Command {
	if opts == nil {
		opts = &GlobalOptions{Secrets: config.OSKeyringStore{}}
	}
	if opts.Secrets == nil {
		opts.Secrets = config.OSKeyringStore{}
	}

	serveOpts := &serveFlags{}

	root := &cobra.Command{
		Use:   "agentic-obs",
		Short: "AI Broadcast Controller for OBS Studio (MCP 2026-07-28)",
		Long: `agentic-obs v2 connects AI agents to OBS Studio (v30–33+, obs-websocket v5.7+)
over MCP 2026-07-28 (stdio & Streamable HTTP) with Hybrid Direct + Pure-Go Code Mode tools,
embedded MCP Apps widgets, Skills over MCP, Durable Tasks, multi-instance OBS supervision,
a Vite/React Broadcast Control Room web dashboard, and a live Charm v2 TUI.

Running "agentic-obs" with no subcommand starts the MCP server ("serve").`,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServe(cmd.Context(), opts, serveOpts)
		},
	}

	root.PersistentFlags().StringVarP(&opts.ConfigPath, "config", "c", "", "Path to config.toml (default: OS user config dir)")
	root.PersistentFlags().StringVar(&opts.LogLevel, "log-level", "", "Override log level (debug, info, warn, error)")
	root.PersistentFlags().StringVar(&opts.LogFormat, "log-format", "", "Override log format (text, json)")

	bindServeFlags(root, serveOpts)

	root.AddCommand(
		newServeCmd(opts),
		newTUICmd(opts),
		newSetupCmd(opts),
		newDoctorCmd(opts),
		newConfigCmd(opts),
		newVersionCmd(),
	)

	return root
}

func loadConfig(opts *GlobalOptions) (*config.Config, string, error) {
	cfgPath := opts.ConfigPath
	if cfgPath == "" {
		cfgPath = config.DefaultConfigPath()
	}
	cfg, err := config.Load(cfgPath, opts.Secrets)
	if err != nil {
		return nil, cfgPath, err
	}
	if opts.LogLevel != "" {
		cfg.Log.Level = strings.ToLower(opts.LogLevel)
	}
	if opts.LogFormat != "" {
		cfg.Log.Format = strings.ToLower(opts.LogFormat)
	}
	if err := cfg.Validate(); err != nil {
		return nil, cfgPath, err
	}
	return cfg, cfgPath, nil
}

// buildLogger configures structured log/slog strictly to stderr (or cfg.Log.File) so stdout
// remains 100% pure for MCP stdio JSON-RPC framing.
func buildLogger(cfg config.LogConfig) (*slog.Logger, func(), error) {
	var level slog.Level
	switch strings.ToLower(cfg.Level) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	var w io.Writer = os.Stderr
	cleanup := func() {}
	if cfg.File != "" {
		if err := os.MkdirAll(filepath.Dir(cfg.File), 0o700); err != nil {
			return nil, nil, fmt.Errorf("create log dir: %w", err)
		}
		f, err := os.OpenFile(cfg.File, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, nil, fmt.Errorf("open log file: %w", err)
		}
		w = f
		cleanup = func() { _ = f.Close() }
	}

	hOpts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if strings.EqualFold(cfg.Format, "json") {
		handler = slog.NewJSONHandler(w, hOpts)
	} else {
		handler = slog.NewTextHandler(w, hOpts)
	}
	logger := slog.New(handler)
	slog.SetDefault(logger)
	return logger, cleanup, nil
}

func applyHostPort(addr string, host *string, port *int) error {
	h, pStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid --web-addr %q (expected host:port): %w", addr, err)
	}
	p, err := strconv.Atoi(pStr)
	if err != nil || p < 0 || p > 65535 {
		return fmt.Errorf("invalid port in --web-addr %q", addr)
	}
	if h != "" {
		*host = h
	}
	*port = p
	return nil
}
