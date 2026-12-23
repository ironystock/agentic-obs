// Package config provides unified TOML configuration, environment overrides,
// and OS keyring secret resolution for agentic-obs v2.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// DefaultInstanceName is the canonical name of the primary OBS instance.
const DefaultInstanceName = "default"

// ToolProfile controls how tools are presented to MCP agents.
type ToolProfile string

const (
	// ToolProfileHybrid exposes curated UI-bound & safety-gated direct tools
	// alongside obs_search + obs_execute sandboxed Code Mode.
	ToolProfileHybrid ToolProfile = "hybrid"
	// ToolProfileCode exposes minimal Code Mode + UI entrypoints for smallest context.
	ToolProfileCode ToolProfile = "code"
	// ToolProfileDirect exposes only curated direct tools without script execution.
	ToolProfileDirect ToolProfile = "direct"
)

// TransportMode selects how the MCP server accepts connections.
type TransportMode string

const (
	TransportStdio TransportMode = "stdio"
	TransportHTTP  TransportMode = "http"
	TransportBoth  TransportMode = "both"
)

// Config is the single canonical configuration structure across CLI, MCP, OBS, Web, and TUI.
type Config struct {
	OBS        OBSConfig        `toml:"obs" json:"obs"`
	MCP        MCPConfig        `toml:"mcp" json:"mcp"`
	Web        WebConfig        `toml:"web" json:"web"`
	Storage    StorageConfig    `toml:"storage" json:"storage"`
	Automation AutomationConfig `toml:"automation" json:"automation"`
	Log        LogConfig        `toml:"log" json:"log"`
}

// OBSConfig holds multi-instance OBS WebSocket settings.
type OBSConfig struct {
	DefaultInstance string                    `toml:"default_instance" json:"default_instance"`
	ResponseTimeout Duration                  `toml:"response_timeout" json:"response_timeout"`
	WriteTimeout    Duration                  `toml:"write_timeout" json:"write_timeout"`
	Instances       map[string]InstanceConfig `toml:"instances" json:"instances"`
}

// InstanceConfig describes one OBS Studio WebSocket target.
type InstanceConfig struct {
	Host       string `toml:"host" json:"host"`
	Port       int    `toml:"port" json:"port"`
	Scheme     string `toml:"scheme" json:"scheme"`                         // "ws" or "wss"
	Password   string `toml:"password,omitempty" json:"password,omitempty"` // Fallback only; prefer OS keyring or env
	UseKeyring bool   `toml:"use_keyring" json:"use_keyring"`
}

// Address returns host:port for connecting to this OBS instance.
func (c InstanceConfig) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// MCPConfig configures the MCP 2026-07-28 server and extensions.
type MCPConfig struct {
	Transport   TransportMode   `toml:"transport" json:"transport"`
	Stateless   bool            `toml:"stateless" json:"stateless"`
	ToolProfile ToolProfile     `toml:"tool_profile" json:"tool_profile"`
	ToolGroups  ToolGroupConfig `toml:"tool_groups" json:"tool_groups"`
	CodeMode    CodeModeConfig  `toml:"code_mode" json:"code_mode"`
}

// ToolGroupConfig is the single source of truth for enabled tool categories.
type ToolGroupConfig struct {
	Core       bool `toml:"core" json:"core"`
	Scenes     bool `toml:"scenes" json:"scenes"`
	Audio      bool `toml:"audio" json:"audio"`
	Visual     bool `toml:"visual" json:"visual"`
	Presets    bool `toml:"presets" json:"presets"`
	Automation bool `toml:"automation" json:"automation"`
	Canvases   bool `toml:"canvases" json:"canvases"`
	CodeMode   bool `toml:"code_mode" json:"code_mode"`
}

// CodeModeConfig governs the in-process pure-Go JavaScript sandbox.
type CodeModeConfig struct {
	TimeoutMs int `toml:"timeout_ms" json:"timeout_ms"`
	MaxCalls  int `toml:"max_calls" json:"max_calls"`
}

// WebConfig configures the embedded HTTP server (Dashboard, REST, SSE, /mcp, /setup).
type WebConfig struct {
	Enabled           bool     `toml:"enabled" json:"enabled"`
	Host              string   `toml:"host" json:"host"`
	Port              int      `toml:"port" json:"port"`
	AuthToken         string   `toml:"auth_token,omitempty" json:"auth_token,omitempty"`
	AllowedOrigins    []string `toml:"allowed_origins,omitempty" json:"allowed_origins,omitempty"`
	ThumbnailCacheSec int      `toml:"thumbnail_cache_sec" json:"thumbnail_cache_sec"`
}

// Addr returns host:port for the HTTP listener.
func (w WebConfig) Addr() string {
	return fmt.Sprintf("%s:%d", w.Host, w.Port)
}

// BaseURL returns the HTTP base URL for local links and URL-mode elicitation.
func (w WebConfig) BaseURL() string {
	host := w.Host
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return fmt.Sprintf("http://%s:%d", host, w.Port)
}

// StorageConfig configures the SQLite runtime state database.
type StorageConfig struct {
	DBPath                  string `toml:"db_path" json:"db_path"`
	MaxScreenshotsPerSource int    `toml:"max_screenshots_per_source" json:"max_screenshots_per_source"`
	ActionRetentionDays     int    `toml:"action_retention_days" json:"action_retention_days"`
}

// AutomationConfig controls automation engine retention and limits.
type AutomationConfig struct {
	ExecutionRetentionDays int `toml:"execution_retention_days" json:"execution_retention_days"`
	RetentionSweepMinutes  int `toml:"retention_sweep_minutes" json:"retention_sweep_minutes"`
	EventBufferSize        int `toml:"event_buffer_size" json:"event_buffer_size"`
}

// LogConfig configures structured slog output (always written to stderr or file, never stdout).
type LogConfig struct {
	Level  string `toml:"level" json:"level"`   // debug, info, warn, error
	Format string `toml:"format" json:"format"` // text, json
	File   string `toml:"file,omitempty" json:"file,omitempty"`
}

// Duration wraps time.Duration for clean TOML/JSON string marshaling (e.g. "10s").
type Duration struct {
	time.Duration
}

// MarshalText implements encoding.TextMarshaler.
func (d Duration) MarshalText() ([]byte, error) {
	return []byte(d.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (d *Duration) UnmarshalText(text []byte) error {
	parsed, err := time.ParseDuration(strings.TrimSpace(string(text)))
	if err != nil {
		return err
	}
	d.Duration = parsed
	return nil
}

// DefaultDir returns the OS-appropriate config/data directory for agentic-obs.
func DefaultDir() string {
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		return filepath.Join(base, "agentic-obs")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".agentic-obs")
	}
	return ".agentic-obs"
}

// DefaultConfigPath returns the default TOML config file path.
func DefaultConfigPath() string {
	if envPath := os.Getenv("AGENTIC_OBS_CONFIG"); envPath != "" {
		return envPath
	}
	return filepath.Join(DefaultDir(), "config.toml")
}

// Default returns a complete, ready-to-use v2 configuration.
func Default() *Config {
	dir := DefaultDir()
	return &Config{
		OBS: OBSConfig{
			DefaultInstance: DefaultInstanceName,
			ResponseTimeout: Duration{10 * time.Second},
			WriteTimeout:    Duration{10 * time.Second},
			Instances: map[string]InstanceConfig{
				DefaultInstanceName: {
					Host:       "127.0.0.1",
					Port:       4455,
					Scheme:     "ws",
					UseKeyring: true,
				},
			},
		},
		MCP: MCPConfig{
			Transport:   TransportStdio,
			Stateless:   false,
			ToolProfile: ToolProfileHybrid,
			ToolGroups:  AllToolGroupsEnabled(),
			CodeMode: CodeModeConfig{
				TimeoutMs: 5000,
				MaxCalls:  64,
			},
		},
		Web: WebConfig{
			Enabled:           true,
			Host:              "127.0.0.1",
			Port:              8765,
			ThumbnailCacheSec: 5,
		},
		Storage: StorageConfig{
			DBPath:                  filepath.Join(dir, "data.sqlite"),
			MaxScreenshotsPerSource: 10,
			ActionRetentionDays:     30,
		},
		Automation: AutomationConfig{
			ExecutionRetentionDays: 30,
			RetentionSweepMinutes:  60,
			EventBufferSize:        256,
		},
		Log: LogConfig{
			Level:  "info",
			Format: "text",
		},
	}
}

// AllToolGroupsEnabled returns a ToolGroupConfig with every group turned on.
func AllToolGroupsEnabled() ToolGroupConfig {
	return ToolGroupConfig{
		Core:       true,
		Scenes:     true,
		Audio:      true,
		Visual:     true,
		Presets:    true,
		Automation: true,
		Canvases:   true,
		CodeMode:   true,
	}
}

// Load reads config from path (falling back to defaults if the file doesn't exist),
// applies environment overrides, resolves keyring secrets, and validates the result.
func Load(path string, secrets SecretStore) (*Config, error) {
	cfg := Default()
	if path == "" {
		path = DefaultConfigPath()
	}

	data, err := os.ReadFile(filepath.Clean(path)) //nolint:gosec // G304: path is explicit user/default config.toml path
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
	} else {
		// Reset default map only if file defines instances.
		var parsed Config
		if err := toml.Unmarshal(data, &parsed); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
		mergeConfig(cfg, &parsed)
	}

	cfg.ApplyEnvOverrides()
	cfg.ResolveSecrets(secrets)

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	return cfg, nil
}

// Save writes cfg to path atomically with restrictive 0600 permissions.
// Passwords stored in the OS keyring are stripped before serializing to disk.
func Save(path string, cfg *Config, secrets SecretStore) error {
	if path == "" {
		path = DefaultConfigPath()
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate config before save: %w", err)
	}

	toWrite := cfg.Clone()
	for name, inst := range toWrite.OBS.Instances {
		if inst.UseKeyring && inst.Password != "" && secrets != nil {
			if err := secrets.Set(KeyringUserForInstance(name), inst.Password); err == nil {
				inst.Password = ""
				toWrite.OBS.Instances[name] = inst
			}
		}
	}

	raw, err := toml.Marshal(toWrite)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, raw, 0o600); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("commit config %s: %w", path, err)
	}
	_ = os.Chmod(path, 0o600)
	return nil
}

// Clone returns a deep copy of Config.
func (c *Config) Clone() *Config {
	cp := *c
	cp.OBS.Instances = make(map[string]InstanceConfig, len(c.OBS.Instances))
	for k, v := range c.OBS.Instances {
		cp.OBS.Instances[k] = v
	}
	if c.Web.AllowedOrigins != nil {
		cp.Web.AllowedOrigins = slices.Clone(c.Web.AllowedOrigins)
	}
	return &cp
}

// ResolveSecrets populates empty instance passwords from the secret store.
func (c *Config) ResolveSecrets(secrets SecretStore) {
	if secrets == nil {
		return
	}
	for name, inst := range c.OBS.Instances {
		if inst.Password == "" && inst.UseKeyring {
			if pw, err := secrets.Get(KeyringUserForInstance(name)); err == nil && pw != "" {
				inst.Password = pw
				c.OBS.Instances[name] = inst
			}
		}
	}
}

// ApplyEnvOverrides applies AGENTIC_OBS_* environment variables over file settings.
func (c *Config) ApplyEnvOverrides() {
	defName := c.OBS.DefaultInstance
	if v := os.Getenv("AGENTIC_OBS_DEFAULT_INSTANCE"); v != "" {
		defName = v
		c.OBS.DefaultInstance = v
	}
	if defName == "" {
		defName = DefaultInstanceName
		c.OBS.DefaultInstance = defName
	}

	inst := c.OBS.Instances[defName]
	if inst.Host == "" {
		inst.Host = "127.0.0.1"
	}
	if inst.Port == 0 {
		inst.Port = 4455
	}
	if inst.Scheme == "" {
		inst.Scheme = "ws"
	}

	if v := os.Getenv("AGENTIC_OBS_HOST"); v != "" {
		inst.Host = v
	}
	if v := os.Getenv("AGENTIC_OBS_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			inst.Port = port
		}
	}
	if v := os.Getenv("AGENTIC_OBS_SCHEME"); v != "" {
		inst.Scheme = v
	}
	if v := os.Getenv("AGENTIC_OBS_PASSWORD"); v != "" {
		inst.Password = v
	}
	c.OBS.Instances[defName] = inst

	// Per-instance password env override: AGENTIC_OBS_INSTANCE_<UPPER>_PASSWORD
	for name, ic := range c.OBS.Instances {
		envKey := "AGENTIC_OBS_INSTANCE_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + "_PASSWORD"
		if v := os.Getenv(envKey); v != "" {
			ic.Password = v
			c.OBS.Instances[name] = ic
		}
	}

	if v := os.Getenv("AGENTIC_OBS_TRANSPORT"); v != "" {
		c.MCP.Transport = TransportMode(strings.ToLower(v))
	}
	if v := os.Getenv("AGENTIC_OBS_TOOL_PROFILE"); v != "" {
		c.MCP.ToolProfile = ToolProfile(strings.ToLower(v))
	}
	if v := os.Getenv("AGENTIC_OBS_STATELESS"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			c.MCP.Stateless = b
		}
	}
	if v := os.Getenv("AGENTIC_OBS_WEB_ENABLED"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			c.Web.Enabled = b
		}
	}
	if v := os.Getenv("AGENTIC_OBS_WEB_HOST"); v != "" {
		c.Web.Host = v
	}
	if v := os.Getenv("AGENTIC_OBS_WEB_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			c.Web.Port = port
		}
	}
	if v := os.Getenv("AGENTIC_OBS_AUTH_TOKEN"); v != "" {
		c.Web.AuthToken = v
	}
	if v := os.Getenv("AGENTIC_OBS_DB"); v != "" {
		c.Storage.DBPath = v
	}
	if v := os.Getenv("AGENTIC_OBS_LOG_LEVEL"); v != "" {
		c.Log.Level = strings.ToLower(v)
	}
	if v := os.Getenv("AGENTIC_OBS_LOG_FORMAT"); v != "" {
		c.Log.Format = strings.ToLower(v)
	}
	if v := os.Getenv("AGENTIC_OBS_LOG_FILE"); v != "" {
		c.Log.File = v
	}
}

// Validate checks every configuration field for consistency and safety.
func (c *Config) Validate() error {
	if len(c.OBS.Instances) == 0 {
		return errors.New("at least one OBS instance must be configured")
	}
	if c.OBS.DefaultInstance == "" {
		return errors.New("obs.default_instance cannot be empty")
	}
	if _, ok := c.OBS.Instances[c.OBS.DefaultInstance]; !ok {
		return fmt.Errorf("obs.default_instance %q not found in obs.instances", c.OBS.DefaultInstance)
	}

	for name, inst := range c.OBS.Instances {
		if strings.TrimSpace(name) == "" {
			return errors.New("obs instance name cannot be empty")
		}
		if strings.TrimSpace(inst.Host) == "" {
			return fmt.Errorf("obs instance %q: host cannot be empty", name)
		}
		if inst.Port < 1 || inst.Port > 65535 {
			return fmt.Errorf("obs instance %q: port %d out of range [1, 65535]", name, inst.Port)
		}
		if inst.Scheme != "" && inst.Scheme != "ws" && inst.Scheme != "wss" {
			return fmt.Errorf("obs instance %q: scheme must be ws or wss, got %q", name, inst.Scheme)
		}
	}

	switch c.MCP.Transport {
	case TransportStdio, TransportHTTP, TransportBoth:
	default:
		return fmt.Errorf("mcp.transport must be stdio, http, or both; got %q", c.MCP.Transport)
	}

	switch c.MCP.ToolProfile {
	case ToolProfileHybrid, ToolProfileCode, ToolProfileDirect:
	default:
		return fmt.Errorf("mcp.tool_profile must be hybrid, code, or direct; got %q", c.MCP.ToolProfile)
	}

	if c.Web.Enabled {
		if c.Web.Port < 0 || c.Web.Port > 65535 {
			return fmt.Errorf("web.port %d out of range [0, 65535]", c.Web.Port)
		}
	}

	if c.Storage.DBPath == "" {
		return errors.New("storage.db_path cannot be empty")
	}

	switch strings.ToLower(c.Log.Level) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("log.level must be debug, info, warn, or error; got %q", c.Log.Level)
	}

	switch strings.ToLower(c.Log.Format) {
	case "text", "json":
	default:
		return fmt.Errorf("log.format must be text or json; got %q", c.Log.Format)
	}

	return nil
}

// InstanceNames returns the sorted list of configured OBS instance names.
func (c *Config) InstanceNames() []string {
	names := make([]string, 0, len(c.OBS.Instances))
	for name := range c.OBS.Instances {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Redacted returns a clone with passwords and auth tokens masked for display/API output.
func (c *Config) Redacted() *Config {
	cp := c.Clone()
	for name, inst := range cp.OBS.Instances {
		if inst.Password != "" {
			inst.Password = "••••••••"
			cp.OBS.Instances[name] = inst
		}
	}
	if cp.Web.AuthToken != "" {
		cp.Web.AuthToken = "••••••••"
	}
	return cp
}

func mergeConfig(dst, src *Config) {
	if src.OBS.DefaultInstance != "" {
		dst.OBS.DefaultInstance = src.OBS.DefaultInstance
	}
	if src.OBS.ResponseTimeout.Duration > 0 {
		dst.OBS.ResponseTimeout = src.OBS.ResponseTimeout
	}
	if src.OBS.WriteTimeout.Duration > 0 {
		dst.OBS.WriteTimeout = src.OBS.WriteTimeout
	}
	if len(src.OBS.Instances) > 0 {
		dst.OBS.Instances = make(map[string]InstanceConfig, len(src.OBS.Instances))
		for k, v := range src.OBS.Instances {
			if v.Scheme == "" {
				v.Scheme = "ws"
			}
			if v.Port == 0 {
				v.Port = 4455
			}
			dst.OBS.Instances[k] = v
		}
	}

	if src.MCP.Transport != "" {
		dst.MCP.Transport = src.MCP.Transport
	}
	dst.MCP.Stateless = src.MCP.Stateless
	if src.MCP.ToolProfile != "" {
		dst.MCP.ToolProfile = src.MCP.ToolProfile
	}
	// If any tool group field was explicitly set in TOML, use src.MCP.ToolGroups.
	if src.MCP.ToolGroups != (ToolGroupConfig{}) {
		dst.MCP.ToolGroups = src.MCP.ToolGroups
	}
	if src.MCP.CodeMode.TimeoutMs > 0 {
		dst.MCP.CodeMode.TimeoutMs = src.MCP.CodeMode.TimeoutMs
	}
	if src.MCP.CodeMode.MaxCalls > 0 {
		dst.MCP.CodeMode.MaxCalls = src.MCP.CodeMode.MaxCalls
	}

	dst.Web.Enabled = src.Web.Enabled
	if src.Web.Host != "" {
		dst.Web.Host = src.Web.Host
	}
	if src.Web.Port != 0 {
		dst.Web.Port = src.Web.Port
	}
	if src.Web.AuthToken != "" {
		dst.Web.AuthToken = src.Web.AuthToken
	}
	if len(src.Web.AllowedOrigins) > 0 {
		dst.Web.AllowedOrigins = slices.Clone(src.Web.AllowedOrigins)
	}
	if src.Web.ThumbnailCacheSec >= 0 && src.Web.Host != "" {
		dst.Web.ThumbnailCacheSec = src.Web.ThumbnailCacheSec
	}

	if src.Storage.DBPath != "" {
		dst.Storage.DBPath = src.Storage.DBPath
	}
	if src.Storage.MaxScreenshotsPerSource > 0 {
		dst.Storage.MaxScreenshotsPerSource = src.Storage.MaxScreenshotsPerSource
	}
	if src.Storage.ActionRetentionDays > 0 {
		dst.Storage.ActionRetentionDays = src.Storage.ActionRetentionDays
	}

	if src.Automation.ExecutionRetentionDays > 0 {
		dst.Automation.ExecutionRetentionDays = src.Automation.ExecutionRetentionDays
	}
	if src.Automation.RetentionSweepMinutes > 0 {
		dst.Automation.RetentionSweepMinutes = src.Automation.RetentionSweepMinutes
	}
	if src.Automation.EventBufferSize > 0 {
		dst.Automation.EventBufferSize = src.Automation.EventBufferSize
	}

	if src.Log.Level != "" {
		dst.Log.Level = src.Log.Level
	}
	if src.Log.Format != "" {
		dst.Log.Format = src.Log.Format
	}
	if src.Log.File != "" {
		dst.Log.File = src.Log.File
	}
}
