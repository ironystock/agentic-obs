package mcpapps

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppsMetadataAndBundleLoading(t *testing.T) {
	apps := AllApps()
	assert.Len(t, apps, 4)

	def, ok := LookupByURI(URIAudioMixer)
	require.True(t, ok)
	assert.Equal(t, "obs_audio", def.BoundTool)

	meta := ToolMeta(def.URI)
	uiMeta, ok := meta["ui"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, URIAudioMixer, uiMeta["resourceUri"])

	// Fallback when bundleFS is nil.
	fallback := LoadBundleHTML(nil, def)
	assert.Contains(t, fallback, "ui/notifications/tool-result")

	// Embedded Vite singlefile bundle takes precedence.
	memFS := fstest.MapFS{
		"apps/audio-mixer.html": {Data: []byte("<!doctype html><html><body>MCP App Audio Mixer</body></html>")},
	}
	assert.Contains(t, LoadBundleHTML(memFS, def), "MCP App Audio Mixer")
}
