package tui

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
)

// SetupResult reports what the interactive setup wizard persisted.
type SetupResult struct {
	ConfigPath string
	Instance   string
	Connected  bool
	OBSVersion string
	Snippet    string
}

// RunSetupWizard runs the Charm huh/v2 interactive onboarding form, saves credentials
// directly to the OS keyring, writes config.toml, optionally tests OBS connectivity,
// and writes ready-to-paste MCP client configuration snippets to out.
func RunSetupWizard(ctx context.Context, configPath string, secrets config.SecretStore, out io.Writer) (*SetupResult, error) {
	if configPath == "" {
		configPath = config.DefaultConfigPath()
	}
	if secrets == nil {
		secrets = config.OSKeyringStore{}
	}

	cfg, err := config.Load(configPath, secrets)
	if err != nil {
		cfg = config.Default()
	}

	instanceName := cfg.OBS.DefaultInstance
	if instanceName == "" {
		instanceName = config.DefaultInstanceName
	}
	ic := cfg.OBS.Instances[instanceName]
	if ic.Host == "" {
		ic.Host = "127.0.0.1"
	}
	if ic.Port == 0 {
		ic.Port = 4455
	}
	if ic.Scheme == "" {
		ic.Scheme = "ws"
	}

	portStr := strconv.Itoa(ic.Port)
	password := ic.Password
	toolProfile := string(cfg.MCP.ToolProfile)
	webEnabled := cfg.Web.Enabled
	webPortStr := strconv.Itoa(cfg.Web.Port)
	testConn := true

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("OBS Instance Name").
				Description("Primary OBS instance identifier (usually 'default')").
				Value(&instanceName).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return fmt.Errorf("instance name cannot be empty")
					}
					return nil
				}),
			huh.NewInput().
				Title("OBS WebSocket Host").
				Description("Hostname or IP where OBS Studio WebSocket v5 is listening").
				Value(&ic.Host).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return fmt.Errorf("host is required")
					}
					return nil
				}),
			huh.NewInput().
				Title("OBS WebSocket Port").
				Description("Default OBS Studio 28–33 WebSocket port is 4455").
				Value(&portStr).
				Validate(func(s string) error {
					p, err := strconv.Atoi(strings.TrimSpace(s))
					if err != nil || p < 1 || p > 65535 {
						return fmt.Errorf("enter a valid port (1–65535)")
					}
					return nil
				}),
			huh.NewSelect[string]().
				Title("WebSocket Scheme").
				Options(
					huh.NewOption("ws:// (local / LAN)", "ws"),
					huh.NewOption("wss:// (TLS reverse proxy)", "wss"),
				).
				Value(&ic.Scheme),
			huh.NewInput().
				Title("OBS WebSocket Password").
				Description("Stored securely in your OS Keyring (leave empty if OBS auth is disabled)").
				EchoMode(huh.EchoModePassword).
				Value(&password),
		).Title(TerminalMark+" agentic-obs  /  1. Connect OBS Studio"),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("MCP Tool Profile").
				Description("Balance direct UI tools vs. Code Mode sandboxed JS execution").
				Options(
					huh.NewOption("Hybrid (Recommended) — 10 direct tools + Code Mode", string(config.ToolProfileHybrid)),
					huh.NewOption("Code Mode — compact context (obs_search + obs_execute + UI apps)", string(config.ToolProfileCode)),
					huh.NewOption("Direct Only — curated domain tools without JS sandbox", string(config.ToolProfileDirect)),
				).
				Value(&toolProfile),
			huh.NewConfirm().
				Title("Enable Embedded Web Dashboard & Streamable HTTP (/mcp)?").
				Value(&webEnabled),
			huh.NewInput().
				Title("Web Dashboard Port").
				Value(&webPortStr).
				Validate(func(s string) error {
					p, err := strconv.Atoi(strings.TrimSpace(s))
					if err != nil || p < 1 || p > 65535 {
						return fmt.Errorf("enter a valid port (1–65535)")
					}
					return nil
				}),
			huh.NewConfirm().
				Title("Test live OBS WebSocket connection now?").
				Value(&testConn),
		).Title(TerminalMark+" agentic-obs  /  2. MCP and dashboard"),
	).WithTheme(huh.ThemeFunc(setupTheme))

	if err := form.RunWithContext(ctx); err != nil {
		return nil, err
	}

	port, _ := strconv.Atoi(strings.TrimSpace(portStr))
	webPort, _ := strconv.Atoi(strings.TrimSpace(webPortStr))

	cfg.OBS.DefaultInstance = strings.TrimSpace(instanceName)
	if cfg.OBS.Instances == nil {
		cfg.OBS.Instances = make(map[string]config.InstanceConfig)
	}
	cfg.OBS.Instances[cfg.OBS.DefaultInstance] = config.InstanceConfig{
		Host:       strings.TrimSpace(ic.Host),
		Port:       port,
		Scheme:     ic.Scheme,
		Password:   password,
		UseKeyring: true,
	}
	cfg.MCP.ToolProfile = config.ToolProfile(toolProfile)
	cfg.Web.Enabled = webEnabled
	cfg.Web.Port = webPort

	if err := config.Save(configPath, cfg, secrets); err != nil {
		return nil, fmt.Errorf("save config: %w", err)
	}

	res := &SetupResult{
		ConfigPath: configPath,
		Instance:   cfg.OBS.DefaultInstance,
		Snippet:    ClientConfigSnippet(cfg),
	}

	if testConn {
		testCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		c := obs.NewClient(obs.ClientOptions{
			Instance:        cfg.OBS.DefaultInstance,
			Host:            strings.TrimSpace(ic.Host),
			Port:            port,
			Scheme:          ic.Scheme,
			Password:        password,
			ResponseTimeout: 4 * time.Second,
			WriteTimeout:    4 * time.Second,
		})
		if err := c.ConnectOnce(testCtx); err == nil {
			res.Connected = true
			if st, err := c.GetOBSStatus(testCtx); err == nil && st != nil {
				res.OBSVersion = st.Version
			}
			_ = c.Stop()
		}
	}

	if out != nil {
		_, _ = fmt.Fprintf(out, "\nSaved configuration to %s (OBS password stored in OS keyring)\n", configPath)
		if testConn {
			if res.Connected {
				_, _ = fmt.Fprintf(out, "OBS connection test: OK (OBS %s)\n", res.OBSVersion)
			} else {
				_, _ = fmt.Fprintf(out, "OBS connection test: OBS not reachable right now (lazy auto-reconnect will connect once OBS opens)\n")
			}
		}
		_, _ = fmt.Fprintf(out, "\n%s\n", res.Snippet)
	}

	return res, nil
}

// ClientConfigSnippet builds copy-pasteable Claude Desktop (stdio) and Streamable HTTP snippets.
func ClientConfigSnippet(cfg *config.Config) string {
	return fmt.Sprintf(`MCP Client Configuration (stdio — Claude Desktop / Cursor):
{
  "mcpServers": {
    "agentic-obs": {
      "command": "agentic-obs",
      "args": ["serve", "--tool-profile", %q]
    }
  }
}

Streamable HTTP Endpoint (MCP 2026-07-28):
  URL:         %s/mcp
  Server Card: %s/.well-known/mcp/server-card.json
  Dashboard:   %s`,
		cfg.MCP.ToolProfile,
		cfg.Web.BaseURL(),
		cfg.Web.BaseURL(),
		cfg.Web.BaseURL(),
	)
}
