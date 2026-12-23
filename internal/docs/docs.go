// Package docs renders the canonical embedded repository documentation to HTML
// (goldmark v1.8) and terminal ANSI (glamour v2), eliminating copy-drift.
package docs

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"

	glamour "charm.land/glamour/v2"
	agenticobs "github.com/ironystock/agentic-obs/v2"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

// Doc describes a canonical embedded markdown document.
type Doc struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	EmbedPath   string `json:"path"`
}

var catalog = []Doc{
	{Name: "README", Title: "Overview", Description: "Project overview, architecture, and quick install", EmbedPath: "README.md"},
	{Name: "QUICKSTART", Title: "Quick Start", Description: "Step-by-step OBS & MCP setup guide", EmbedPath: "docs/QUICKSTART.md"},
	{Name: "TOOLS", Title: "Tool & Code Mode Reference", Description: "Hybrid direct tools and Code Mode API guide", EmbedPath: "docs/TOOLS.md"},
	{Name: "RESOURCES", Title: "Resources & MCP Apps", Description: "OBS resources, MCP Apps widgets, Skills, and Tasks", EmbedPath: "docs/RESOURCES.md"},
	{Name: "API", Title: "HTTP & SSE API", Description: "Web dashboard REST, SSE, and Streamable HTTP endpoints", EmbedPath: "docs/API.md"},
	{Name: "SCREENSHOTS", Title: "Visual Monitoring", Description: "Screenshot capture and visual AI workflows", EmbedPath: "docs/SCREENSHOTS.md"},
	{Name: "BUILD", Title: "Building & Releases", Description: "Go 1.27, Vite UI build, testing, and GoReleaser", EmbedPath: "docs/BUILD.md"},
	{Name: "TROUBLESHOOTING", Title: "Troubleshooting", Description: "Diagnostics via agentic-obs doctor and common fixes", EmbedPath: "docs/TROUBLESHOOTING.md"},
}

var (
	mdEngine = goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(html.WithHardWraps()),
	)
	htmlSanitizer = bluemonday.UGCPolicy()
)

// List returns all canonical embedded documents.
func List() []Doc {
	return slices.Clone(catalog)
}

// Get looks up metadata for a document by name (case-insensitive).
func Get(name string) (Doc, error) {
	clean := strings.TrimSuffix(strings.ToUpper(path.Base(name)), ".MD")
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return Doc{}, fmt.Errorf("invalid document name %q", name)
	}
	for _, d := range catalog {
		if d.Name == clean {
			return d, nil
		}
	}
	return Doc{}, fmt.Errorf("document %q not found", name)
}

// Content returns the raw canonical markdown string for name.
func Content(name string) (string, error) {
	doc, err := Get(name)
	if err != nil {
		return "", err
	}
	raw, err := agenticobs.DocsFS.ReadFile(doc.EmbedPath)
	if err != nil {
		return "", fmt.Errorf("read embedded doc %s: %w", doc.EmbedPath, err)
	}
	return string(raw), nil
}

// RenderHTML converts canonical markdown to sanitized HTML.
func RenderHTML(name string) (string, error) {
	md, err := Content(name)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := mdEngine.Convert([]byte(md), &buf); err != nil {
		return "", fmt.Errorf("render HTML: %w", err)
	}
	return htmlSanitizer.Sanitize(buf.String()), nil
}

// RenderTerminal converts canonical markdown to styled ANSI terminal text using Glamour v2.
func RenderTerminal(name string, width int) (string, error) {
	md, err := Content(name)
	if err != nil {
		return "", err
	}
	if width <= 0 {
		width = 80
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return "", fmt.Errorf("create glamour v2 renderer: %w", err)
	}
	out, err := r.Render(md)
	if err != nil {
		return "", fmt.Errorf("render terminal markdown: %w", err)
	}
	return out, nil
}
