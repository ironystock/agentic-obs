package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runCLI(t *testing.T, secrets config.SecretStore, args ...string) string {
	t.Helper()
	cmd := NewRootCmd(&GlobalOptions{Secrets: secrets})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	require.NoError(t, cmd.Execute())
	return out.String()
}

func TestCLIVersionConfigAndDoctor(t *testing.T) {
	secrets := config.NewMemorySecretStore()
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")
	dbPath := filepath.Join(tmpDir, "data.sqlite")

	// 1. version --json
	verJSON := runCLI(t, secrets, "version", "--json")
	var v map[string]any
	require.NoError(t, json.Unmarshal([]byte(verJSON), &v))
	assert.Equal(t, "agentic-obs", v["app_name"])
	assert.NotEmpty(t, v["version"])

	// 2. config init & config path
	initOut := runCLI(t, secrets, "--config", cfgPath, "config", "init")
	assert.Contains(t, initOut, cfgPath)

	pathOut := runCLI(t, secrets, "--config", cfgPath, "config", "path")
	assert.Contains(t, pathOut, cfgPath)

	// 3. config show redacts keyring secrets!
	require.NoError(t, secrets.Set(config.KeyringUserForInstance("default"), "super-secret-obs-pw"))
	showOut := runCLI(t, secrets, "--config", cfgPath, "config", "show")
	assert.NotContains(t, showOut, "super-secret-obs-pw")
	assert.Contains(t, showOut, "••••••••")

	// 4. doctor --json --skip-obs verifies config, keyring, sqlite, and embedded bundles
	t.Setenv("AGENTIC_OBS_DB", dbPath)
	docOut := runCLI(t, secrets, "--config", cfgPath, "doctor", "--json", "--skip-obs")
	var d struct {
		OK     bool          `json:"ok"`
		Checks []doctorCheck `json:"checks"`
	}
	require.NoError(t, json.Unmarshal([]byte(docOut), &d))
	assert.True(t, d.OK)
	assert.GreaterOrEqual(t, len(d.Checks), 4)
}
