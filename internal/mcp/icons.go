package mcp

import (
	"encoding/base64"
	"sync"

	agenticobs "github.com/ironystock/agentic-obs/v2"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	iconsOnce   sync.Once
	cachedIcons []mcpsdk.Icon
)

// BrandIcons returns light/dark SVG data-URI icons for MCP Implementation, Tools, Resources, and Prompts.
func BrandIcons() []mcpsdk.Icon {
	iconsOnce.Do(func() {
		raw, err := agenticobs.BrandFS.ReadFile("design/favicon.svg")
		if err != nil || len(raw) == 0 {
			return
		}
		uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(raw)
		cachedIcons = []mcpsdk.Icon{
			{
				Source:   uri,
				MIMEType: "image/svg+xml",
				Sizes:    []string{"any"},
				Theme:    mcpsdk.IconThemeDark,
			},
			{
				Source:   uri,
				MIMEType: "image/svg+xml",
				Sizes:    []string{"any"},
				Theme:    mcpsdk.IconThemeLight,
			},
		}
	})
	return cachedIcons
}
