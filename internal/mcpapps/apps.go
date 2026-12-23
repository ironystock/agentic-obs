// Package mcpapps implements the stable MCP Apps extension (io.modelcontextprotocol/ui)
// directly inside agentic-obs, replacing the deprecated SEP-1865 mcpui-go package.
package mcpapps

import (
	"fmt"
	"io/fs"
	"path"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// ExtensionID is the official MCP Apps extension identifier.
	ExtensionID = "io.modelcontextprotocol/ui"

	// MIMETypeMCPApp is the canonical MCP Apps resource MIME type.
	MIMETypeMCPApp = "text/html;profile=mcp-app"

	// Canonical UI resource URIs bound to agentic-obs tools via _meta.ui.resourceUri.
	URIStatusDashboard   = "ui://agentic-obs/status-dashboard"
	URIScenePreview      = "ui://agentic-obs/scene-preview"
	URIAudioMixer        = "ui://agentic-obs/audio-mixer"
	URIScreenshotGallery = "ui://agentic-obs/screenshot-gallery"
)

// AppDefinition describes one embedded MCP App UI surface.
type AppDefinition struct {
	URI           string
	Slug          string
	Name          string
	Title         string
	Description   string
	BoundTool     string
	PrefersBorder bool
}

// CSP defines the Content Security Policy declared in resource _meta.ui.csp.
type CSP struct {
	ConnectDomains  []string `json:"connectDomains,omitempty"`
	ResourceDomains []string `json:"resourceDomains,omitempty"`
	FrameDomains    []string `json:"frameDomains,omitempty"`
	BaseURIDomains  []string `json:"baseUriDomains,omitempty"`
}

// Permissions declares sandboxed browser permissions (none requested by default).
type Permissions struct {
	Camera         *struct{} `json:"camera,omitempty"`
	Microphone     *struct{} `json:"microphone,omitempty"`
	Geolocation    *struct{} `json:"geolocation,omitempty"`
	ClipboardWrite *struct{} `json:"clipboardWrite,omitempty"`
}

// AllApps returns all canonical MCP App definitions in agentic-obs v2.
func AllApps() []AppDefinition {
	return []AppDefinition{
		{
			URI:           URIStatusDashboard,
			Slug:          "status-dashboard",
			Name:          "status-dashboard",
			Title:         "OBS Broadcast Status",
			Description:   "Live broadcast telemetry, tally indicators, FPS/CPU health, and multi-instance switcher.",
			BoundTool:     "obs_status",
			PrefersBorder: true,
		},
		{
			URI:           URIScenePreview,
			Slug:          "scene-preview",
			Name:          "scene-preview",
			Title:         "OBS Scene Switcher",
			Description:   "Interactive scene preview grid with live thumbnails, Studio Mode preview/program staging, and transition trigger.",
			BoundTool:     "obs_scenes",
			PrefersBorder: true,
		},
		{
			URI:           URIAudioMixer,
			Slug:          "audio-mixer",
			Name:          "audio-mixer",
			Title:         "OBS Audio Mixer",
			Description:   "Logarithmic pro-audio faders, dB readouts, and instant mute controls bridged over MCP Apps JSON-RPC.",
			BoundTool:     "obs_audio",
			PrefersBorder: true,
		},
		{
			URI:           URIScreenshotGallery,
			Slug:          "screenshot-gallery",
			Name:          "screenshot-gallery",
			Title:         "OBS Visual Monitor",
			Description:   "Live screenshot monitoring gallery with capture cadence controls and instant snapshot triggers.",
			BoundTool:     "obs_screenshots",
			PrefersBorder: true,
		},
	}
}

// CapabilitySettings returns the extension capability payload advertised in ServerCapabilities.Extensions.
func CapabilitySettings() map[string]any {
	return map[string]any{
		"mimeTypes": []string{MIMETypeMCPApp},
	}
}

// ToolMeta builds the MCP Apps _meta.ui binding attached to a tool definition.
func ToolMeta(resourceURI string) mcpsdk.Meta {
	return mcpsdk.Meta{
		"ui": map[string]any{
			"resourceUri": resourceURI,
			"visibility":  []string{"model", "app"},
		},
	}
}

// ResourceMeta builds the MCP Apps _meta.ui sandbox metadata attached to a UI resource.
func ResourceMeta(connectDomains []string, prefersBorder bool) mcpsdk.Meta {
	return mcpsdk.Meta{
		"ui": map[string]any{
			"csp": CSP{
				ConnectDomains:  connectDomains,
				ResourceDomains: connectDomains,
			},
			"permissions":   Permissions{},
			"prefersBorder": prefersBorder,
		},
	}
}

// LookupByURI finds an AppDefinition by its ui:// URI.
func LookupByURI(uri string) (AppDefinition, bool) {
	for _, a := range AllApps() {
		if a.URI == uri {
			return a, true
		}
	}
	return AppDefinition{}, false
}

// LoadBundleHTML reads the self-contained Vite single-file HTML bundle for slug from bundleFS,
// falling back to a minimal spec-conformant MCP Apps bridge page if the asset is not present.
func LoadBundleHTML(bundleFS fs.FS, def AppDefinition) string {
	if bundleFS != nil {
		candidates := []string{
			path.Join("apps", def.Slug+".html"),
			def.Slug + ".html",
			"mcp-app.html",
		}
		for _, p := range candidates {
			if data, err := fs.ReadFile(bundleFS, p); err == nil && len(data) > 0 {
				return string(data)
			}
		}
	}
	return fallbackMCPAppHTML(def)
}

func fallbackMCPAppHTML(def AppDefinition) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>agentic-obs — %s</title>
<style>
  :root { color-scheme: dark light; font-family: system-ui, -apple-system, sans-serif; }
  body { margin: 0; padding: 16px; background: #090a0b; color: #f7f5ef; }
  .card { border: 1px solid #36373a; border-radius: 10px; padding: 16px; background: #141517; }
  strong::before { content: "❯● "; color: #ff4028; }
  h1 { margin: 12px 0 8px; font-size: 16px; }
  pre { margin: 8px 0 0; font-size: 12px; overflow: auto; max-height: 360px; background: #090a0b; padding: 12px; border-radius: 6px; }
</style>
</head>
<body>
  <div class="card">
    <strong>agentic-obs</strong>
    <h1>%s</h1>
    <div id="status">Waiting for MCP Apps host tool result...</div>
    <pre id="payload"></pre>
  </div>
  <script>
    const slug = %q;
    window.addEventListener("message", (ev) => {
      const msg = ev.data;
      if (!msg || typeof msg !== "object") return;
      if (msg.method === "ui/notifications/tool-result" || msg.method === "ui/notifications/tool-input") {
        document.getElementById("status").textContent = slug + " — " + msg.method;
        document.getElementById("payload").textContent = JSON.stringify(msg.params, null, 2);
      }
    });
    window.parent?.postMessage({ jsonrpc: "2.0", id: 1, method: "ui/initialize", params: { appInfo: { name: slug, version: "2.0.0" } } }, "*");
  </script>
</body>
</html>`, def.Title, def.Title, def.Slug)
}
