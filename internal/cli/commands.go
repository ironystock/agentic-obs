package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	agenticobs "github.com/ironystock/agentic-obs/v2"
	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/buildinfo"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/mcp"
	"github.com/ironystock/agentic-obs/v2/internal/mcpapps"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	"github.com/ironystock/agentic-obs/v2/internal/tui"
	"github.com/ironystock/agentic-obs/v2/internal/web"
	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
)

func newTUICmd(opts *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Launch the live Charm v2 terminal Broadcast Control Room",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, _, err := loadConfig(opts)
			if err != nil {
				return err
			}
			// Suppress console slog noise while alt-screen TUI owns the terminal.
			cfg.Log.Level = "error"
			logger, closeLog, err := buildLogger(cfg.Log)
			if err != nil {
				return err
			}
			defer closeLog()

			ctx := cmd.Context()
			db, err := storage.Open(ctx, storage.Options{Path: cfg.Storage.DBPath})
			if err != nil {
				return fmt.Errorf("open storage: %w", err)
			}
			defer func() { _ = db.Close() }()

			bus := obs.NewEventBus()
			obsMgr := obs.NewManager(cfg.OBS, bus, logger)
			if err := obsMgr.Start(ctx); err != nil {
				return err
			}
			defer func() { _ = obsMgr.Stop() }()

			autoEng := automation.NewEngine(db, obsMgr, automation.Options{Logger: logger})
			if err := autoEng.Start(ctx); err != nil {
				return err
			}
			defer autoEng.Stop()

			return tui.Run(ctx, tui.Options{
				Config:     cfg,
				OBSMgr:     obsMgr,
				DB:         db,
				Automation: autoEng,
			})
		},
	}
}

func newSetupCmd(opts *GlobalOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Interactive onboarding wizard (config.toml + OS keyring)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfgPath := opts.ConfigPath
			if cfgPath == "" {
				cfgPath = config.DefaultConfigPath()
			}
			_, err := tui.RunSetupWizard(cmd.Context(), cfgPath, opts.Secrets, cmd.OutOrStdout())
			return err
		},
	}
}

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok, warn, fail
	Detail string `json:"detail"`
}

func newDoctorCmd(opts *GlobalOptions) *cobra.Command {
	var asJSON bool
	var skipOBS bool

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Verify config, OS keyring, SQLite health, embedded assets, and OBS connectivity",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			var checks []doctorCheck
			hasFailure := false

			cfg, cfgPath, err := loadConfig(opts)
			if err != nil {
				checks = append(checks, doctorCheck{Name: "config", Status: "fail", Detail: err.Error()})
				hasFailure = true
			} else {
				exists := "default in-memory (run `agentic-obs config init` or `setup` to persist)"
				if _, statErr := os.Stat(cfgPath); statErr == nil {
					exists = cfgPath
				}
				checks = append(checks, doctorCheck{
					Name:   "config",
					Status: "ok",
					Detail: fmt.Sprintf("%s (profile=%s, transport=%s, instances=%d)", exists, cfg.MCP.ToolProfile, cfg.MCP.Transport, len(cfg.OBS.Instances)),
				})
			}

			// Keyring check
			if opts.Secrets != nil {
				_, kErr := opts.Secrets.Get(config.KeyringUserForInstance("__doctor_probe__"))
				if kErr == nil || errors.Is(kErr, config.ErrSecretNotFound) {
					checks = append(checks, doctorCheck{Name: "keyring", Status: "ok", Detail: "OS keyring accessible"})
				} else {
					checks = append(checks, doctorCheck{Name: "keyring", Status: "warn", Detail: fmt.Sprintf("keyring probe warning: %v", kErr)})
				}
			}

			// SQLite storage check
			if cfg != nil {
				db, dbErr := storage.Open(ctx, storage.Options{Path: cfg.Storage.DBPath})
				if dbErr != nil {
					checks = append(checks, doctorCheck{Name: "sqlite", Status: "fail", Detail: dbErr.Error()})
					hasFailure = true
				} else {
					ver, _ := db.SchemaVersion(ctx)
					_ = db.Close()
					checks = append(checks, doctorCheck{Name: "sqlite", Status: "ok", Detail: fmt.Sprintf("%s (schema v%d)", cfg.Storage.DBPath, ver)})
				}
			}

			// Embedded MCP Apps & Skills check
			appsCount := 0
			for _, app := range mcpapps.AllApps() {
				if html := mcpapps.LoadBundleHTML(web.AppsFS(), app); len(html) > 0 {
					appsCount++
				}
			}
			skillsReg, skErr := mcp.LoadSkills(agenticobs.SkillsFS)
			skillsCount := 0
			if skErr == nil {
				skillsCount = len(skillsReg.List())
			}
			checks = append(checks, doctorCheck{
				Name:   "bundles",
				Status: "ok",
				Detail: fmt.Sprintf("%d embedded MCP Apps, %d embedded Agent Skills, %d OBS WebSocket requests indexed", appsCount, skillsCount, len(obs.Catalog())),
			})

			// Live OBS instance reachability
			if cfg != nil && !skipOBS {
				for _, name := range cfg.InstanceNames() {
					ic := cfg.OBS.Instances[name]
					dialCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
					c := obs.NewClient(obs.ClientOptions{
						Instance:        name,
						Host:            ic.Host,
						Port:            ic.Port,
						Scheme:          ic.Scheme,
						Password:        ic.Password,
						ResponseTimeout: 2 * time.Second,
						WriteTimeout:    2 * time.Second,
					})
					if err := c.ConnectOnce(dialCtx); err != nil {
						checks = append(checks, doctorCheck{
							Name:   "obs:" + name,
							Status: "warn",
							Detail: fmt.Sprintf("%s://%s unreachable (%v) — start OBS with WebSocket v5 enabled", ic.Scheme, ic.Address(), err),
						})
					} else {
						st, _ := c.GetOBSStatus(dialCtx)
						_ = c.Stop()
						ver := "connected"
						if st != nil {
							ver = fmt.Sprintf("OBS %s / ws %s (%s)", st.Version, st.WebSocketVersion, st.Platform)
						}
						checks = append(checks, doctorCheck{
							Name:   "obs:" + name,
							Status: "ok",
							Detail: fmt.Sprintf("%s://%s — %s", ic.Scheme, ic.Address(), ver),
						})
					}
					cancel()
				}
			}

			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				_ = enc.Encode(map[string]any{
					"version": buildinfo.Version,
					"ok":      !hasFailure,
					"checks":  checks,
				})
			} else {
				_, _ = fmt.Fprintf(out, "agentic-obs doctor (%s)\n", buildinfo.FullVersion())
				for _, ck := range checks {
					tag := "[OK]  "
					switch ck.Status {
					case "warn":
						tag = "[WARN]"
					case "fail":
						tag = "[FAIL]"
					}
					_, _ = fmt.Fprintf(out, "  %s %-14s %s\n", tag, ck.Name, ck.Detail)
				}
			}

			if hasFailure {
				return fmt.Errorf("doctor detected one or more fatal configuration errors")
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "Output diagnostics as JSON")
	cmd.Flags().BoolVar(&skipOBS, "skip-obs", false, "Skip live OBS WebSocket dial checks")
	return cmd
}

func newConfigCmd(opts *GlobalOptions) *cobra.Command {
	cfgCmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect or initialize agentic-obs TOML configuration",
	}

	cfgCmd.AddCommand(
		&cobra.Command{
			Use:   "path",
			Short: "Print the resolved config.toml path",
			RunE: func(cmd *cobra.Command, _ []string) error {
				p := opts.ConfigPath
				if p == "" {
					p = config.DefaultConfigPath()
				}
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), p)
				return nil
			},
		},
		&cobra.Command{
			Use:   "show",
			Short: "Display the active configuration (secrets redacted)",
			RunE: func(cmd *cobra.Command, _ []string) error {
				cfg, _, err := loadConfig(opts)
				if err != nil {
					return err
				}
				raw, err := toml.Marshal(cfg.Redacted())
				if err != nil {
					return err
				}
				_, _ = fmt.Fprint(cmd.OutOrStdout(), string(raw))
				return nil
			},
		},
	)

	var force bool
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Write a default config.toml file",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := opts.ConfigPath
			if p == "" {
				p = config.DefaultConfigPath()
			}
			if !force {
				if _, err := os.Stat(p); err == nil {
					return fmt.Errorf("config already exists at %s (pass --force to overwrite)", p)
				}
			}
			if err := config.Save(p, config.Default(), opts.Secrets); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Initialized default configuration at %s\n", p)
			return nil
		},
	}
	initCmd.Flags().BoolVar(&force, "force", false, "Overwrite existing config.toml")
	cfgCmd.AddCommand(initCmd)

	return cfgCmd
}

func newVersionCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print build version and Go toolchain metadata",
		RunE: func(cmd *cobra.Command, _ []string) error {
			info := buildinfo.Get()
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(info)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s %s (%s %s)\n", info.AppName, buildinfo.FullVersion(), info.GoVersion, info.Platform)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output version metadata as JSON")
	return cmd
}
