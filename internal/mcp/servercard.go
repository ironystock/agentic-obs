package mcp

import (
	"github.com/ironystock/agentic-obs/v2/internal/buildinfo"
	"github.com/ironystock/agentic-obs/v2/internal/mcpapps"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ServerCard represents the static pre-connection discovery manifest served at
// `/.well-known/mcp/server-card.json` (MCP Server Cards extension).
type ServerCard struct {
	Schema          string              `json:"$schema"`
	Name            string              `json:"name"`
	Title           string              `json:"title"`
	Description     string              `json:"description"`
	Version         string              `json:"version"`
	ProtocolVersion string              `json:"protocolVersion"`
	WebsiteURL      string              `json:"websiteUrl"`
	Icons           []mcpsdk.Icon       `json:"icons,omitempty"`
	Transports      []TransportEndpoint `json:"transports"`
	Extensions      map[string]any      `json:"extensions"`
	ToolProfile     string              `json:"toolProfile"`
	ToolGroups      map[string]bool     `json:"toolGroups"`
	Skills          []string            `json:"skills"`
	Instances       []string            `json:"obsInstances"`
	Auth            ServerCardAuth      `json:"auth"`
}

// TransportEndpoint advertises one reachable MCP transport.
type TransportEndpoint struct {
	Type      string `json:"type"`
	URL       string `json:"url,omitempty"`
	Stateless bool   `json:"stateless,omitempty"`
}

// ServerCardAuth describes authentication requirements for HTTP clients.
type ServerCardAuth struct {
	Required bool     `json:"required"`
	Schemes  []string `json:"schemes,omitempty"`
}

// ServerCard generates the current discovery Server Card for this instance.
func (s *Server) ServerCard() ServerCard {
	transports := []TransportEndpoint{
		{Type: "stdio"},
	}
	if s.cfg.Web.Enabled {
		transports = append(transports, TransportEndpoint{
			Type:      "streamable-http",
			URL:       s.cfg.Web.BaseURL() + "/mcp",
			Stateless: s.cfg.MCP.Stateless,
		})
	}

	skillNames := make([]string, 0)
	for _, sk := range s.skills.List() {
		skillNames = append(skillNames, sk.Name)
	}

	var instances []string
	if s.obsMgr != nil {
		instances = s.obsMgr.Names()
	}

	auth := ServerCardAuth{Required: s.cfg.Web.AuthToken != ""}
	if auth.Required {
		auth.Schemes = []string{"bearer"}
	}

	s.toolMu.RLock()
	tg := s.toolGroups
	profile := string(s.toolProfile)
	s.toolMu.RUnlock()

	return ServerCard{
		Schema:          "https://modelcontextprotocol.io/schemas/server-card/v1.json",
		Name:            buildinfo.AppName,
		Title:           "agentic-obs — AI Broadcast Controller for OBS Studio",
		Description:     "Multi-instance OBS Studio MCP 2026-07-28 server with Hybrid Direct + Pure-Go Code Mode tools, MCP Apps, Skills over MCP, and Durable Tasks.",
		Version:         buildinfo.Version,
		ProtocolVersion: "2026-07-28",
		WebsiteURL:      "https://github.com/ironystock/agentic-obs",
		Icons:           BrandIcons(),
		Transports:      transports,
		Extensions: map[string]any{
			mcpapps.ExtensionID: mcpapps.CapabilitySettings(),
			SkillsExtensionID:   map[string]any{"count": len(skillNames)},
			TasksExtensionID:    map[string]any{"durable": true},
		},
		ToolProfile: profile,
		ToolGroups: map[string]bool{
			"core":       tg.Core,
			"scenes":     tg.Scenes,
			"audio":      tg.Audio,
			"visual":     tg.Visual,
			"presets":    tg.Presets,
			"automation": tg.Automation,
			"canvases":   tg.Canvases,
			"code_mode":  tg.CodeMode,
		},
		Skills:    skillNames,
		Instances: instances,
		Auth:      auth,
	}
}
