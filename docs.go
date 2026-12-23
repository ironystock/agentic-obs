// Package agenticobs exposes canonical embedded documentation, skills, and brand assets
// directly from the repository root so embedded content can never drift from source files.
package agenticobs

import "embed"

// DocsFS embeds the canonical markdown documentation.
//
//go:embed README.md docs/QUICKSTART.md docs/TOOLS.md docs/RESOURCES.md docs/API.md docs/BUILD.md docs/TROUBLESHOOTING.md docs/SCREENSHOTS.md
var DocsFS embed.FS

// SkillsFS embeds the Agent Skills packages served natively over MCP (io.modelcontextprotocol/skills).
//
//go:embed skills
var SkillsFS embed.FS

// BrandFS embeds the SVG brand assets (logo and favicon) used by MCP Icons and the Web UI.
//
//go:embed design/logo.svg design/favicon.svg
var BrandFS embed.FS
