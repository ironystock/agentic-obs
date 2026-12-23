// Package web implements the embedded HTTP server for agentic-obs v2,
// serving the Vite/React Broadcast Control Room SPA, REST & SSE APIs,
// Streamable HTTP MCP (/mcp), Server Card (/.well-known/mcp/server-card.json),
// binary screenshot endpoints, and the local /setup URL-elicitation onboarding page.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawDistFS embed.FS

// DistFS returns the embedded Vite SPA & assets filesystem rooted at dist/.
func DistFS() fs.FS {
	sub, err := fs.Sub(rawDistFS, "dist")
	if err != nil {
		return rawDistFS
	}
	return sub
}

// AppsFS returns the embedded filesystem containing single-file MCP Apps bundles
// at apps/<slug>.html for mcpapps.LoadBundleHTML.
func AppsFS() fs.FS {
	return DistFS()
}
