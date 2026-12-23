package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultConfigValid(t *testing.T) {
	cfg := Default()
	require.NoError(t, cfg.Validate())
	assert.Equal(t, DefaultInstanceName, cfg.OBS.DefaultInstance)
	assert.Equal(t, ToolProfileHybrid, cfg.MCP.ToolProfile)
	assert.Equal(t, TransportStdio, cfg.MCP.Transport)
	assert.True(t, cfg.MCP.ToolGroups.Automation)
	assert.True(t, cfg.MCP.ToolGroups.CodeMode)
	assert.Equal(t, 10*time.Second, cfg.OBS.ResponseTimeout.Duration)
}

func TestSaveAndLoadWithKeyring(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.toml")
	store := NewMemorySecretStore()

	cfg := Default()
	cfg.Storage.DBPath = filepath.Join(tmp, "data.sqlite")
	cfg.OBS.Instances["default"] = InstanceConfig{
		Host:       "127.0.0.1",
		Port:       4455,
		Scheme:     "ws",
		Password:   "super-secret-obs",
		UseKeyring: true,
	}
	cfg.OBS.Instances["stream-pc"] = InstanceConfig{
		Host:       "192.168.1.50",
		Port:       4456,
		Scheme:     "ws",
		Password:   "stream-secret",
		UseKeyring: true,
	}
	cfg.MCP.Transport = TransportBoth
	cfg.Web.Port = 9090

	require.NoError(t, Save(path, cfg, store))

	// Ensure passwords were NOT serialized to disk.
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "super-secret-obs")
	assert.NotContains(t, string(raw), "stream-secret")

	// Reload and verify keyring resolution restores both passwords.
	loaded, err := Load(path, store)
	require.NoError(t, err)
	assert.Equal(t, "super-secret-obs", loaded.OBS.Instances["default"].Password)
	assert.Equal(t, "stream-secret", loaded.OBS.Instances["stream-pc"].Password)
	assert.Equal(t, TransportBoth, loaded.MCP.Transport)
	assert.Equal(t, 9090, loaded.Web.Port)
	assert.Equal(t, []string{"default", "stream-pc"}, loaded.InstanceNames())
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv("AGENTIC_OBS_HOST", "10.0.0.42")
	t.Setenv("AGENTIC_OBS_PORT", "4499")
	t.Setenv("AGENTIC_OBS_PASSWORD", "env-pass")
	t.Setenv("AGENTIC_OBS_TRANSPORT", "http")
	t.Setenv("AGENTIC_OBS_TOOL_PROFILE", "code")
	t.Setenv("AGENTIC_OBS_WEB_PORT", "9876")
	t.Setenv("AGENTIC_OBS_LOG_LEVEL", "debug")

	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"), NewMemorySecretStore())
	require.NoError(t, err)
	assert.Equal(t, "10.0.0.42", cfg.OBS.Instances["default"].Host)
	assert.Equal(t, 4499, cfg.OBS.Instances["default"].Port)
	assert.Equal(t, "env-pass", cfg.OBS.Instances["default"].Password)
	assert.Equal(t, TransportHTTP, cfg.MCP.Transport)
	assert.Equal(t, ToolProfileCode, cfg.MCP.ToolProfile)
	assert.Equal(t, 9876, cfg.Web.Port)
	assert.Equal(t, "debug", cfg.Log.Level)
}

func TestValidateErrors(t *testing.T) {
	cfg := Default()
	cfg.OBS.DefaultInstance = "missing"
	assert.Error(t, cfg.Validate())

	cfg = Default()
	cfg.MCP.Transport = "invalid"
	assert.Error(t, cfg.Validate())

	cfg = Default()
	cfg.MCP.ToolProfile = "bogus"
	assert.Error(t, cfg.Validate())

	cfg = Default()
	inst := cfg.OBS.Instances["default"]
	inst.Port = 70000
	cfg.OBS.Instances["default"] = inst
	assert.Error(t, cfg.Validate())
}

func TestRedacted(t *testing.T) {
	cfg := Default()
	inst := cfg.OBS.Instances["default"]
	inst.Password = "secret"
	cfg.OBS.Instances["default"] = inst
	cfg.Web.AuthToken = "tok123"

	redacted := cfg.Redacted()
	assert.Equal(t, "••••••••", redacted.OBS.Instances["default"].Password)
	assert.Equal(t, "••••••••", redacted.Web.AuthToken)
	assert.Equal(t, "secret", cfg.OBS.Instances["default"].Password)
}
