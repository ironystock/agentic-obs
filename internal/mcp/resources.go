package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/ironystock/agentic-obs/v2/internal/mcpapps"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// URI builders for multi-instance v2 OBS resources.
func SceneURI(instance, name string) string {
	return fmt.Sprintf("obs://%s/scene/%s", instance, url.PathEscape(name))
}

func PresetURI(instance, name string) string {
	return fmt.Sprintf("obs://%s/preset/%s", instance, url.PathEscape(name))
}

func ScreenshotURI(instance, name string) string {
	return fmt.Sprintf("obs://%s/screenshot/%s", instance, url.PathEscape(name))
}

func CanvasURI(instance, uuid string) string {
	return fmt.Sprintf("obs://%s/canvas/%s", instance, url.PathEscape(uuid))
}

func (s *Server) registerResources() {
	// Dynamic URI templates
	s.mcpServer.AddResourceTemplate(&mcpsdk.ResourceTemplate{
		URITemplate: "obs://{instance}/scene/{sceneName}",
		Name:        "obs-scene",
		Title:       "OBS Scene Configuration",
		Description: "Live scene items, visibility, and transforms for an OBS scene.",
		MIMEType:    "application/json",
	}, s.handleReadSceneResource)

	s.mcpServer.AddResourceTemplate(&mcpsdk.ResourceTemplate{
		URITemplate: "obs://{instance}/preset/{presetName}",
		Name:        "obs-preset",
		Title:       "OBS Scene Preset",
		Description: "Saved source visibility preset stored in SQLite.",
		MIMEType:    "application/json",
	}, s.handleReadPresetResource)

	s.mcpServer.AddResourceTemplate(&mcpsdk.ResourceTemplate{
		URITemplate: "obs://{instance}/screenshot/{sourceName}",
		Name:        "obs-screenshot",
		Title:       "OBS Screenshot Frame",
		Description: "Latest raw binary image captured by a screenshot monitoring source.",
		MIMEType:    "image/png",
	}, s.handleReadScreenshotResource)

	s.mcpServer.AddResourceTemplate(&mcpsdk.ResourceTemplate{
		URITemplate: "obs://{instance}/canvas/{canvasUuid}",
		Name:        "obs-canvas",
		Title:       "OBS 30–33 Canvas",
		Description: "Canvas metadata and its scene list.",
		MIMEType:    "application/json",
	}, s.handleReadCanvasResource)

	// Native MCP Apps (io.modelcontextprotocol/ui) concrete resources
	connectDomains := []string{}
	if s.cfg.Web.Enabled {
		connectDomains = []string{s.cfg.Web.BaseURL()}
	}
	for _, app := range mcpapps.AllApps() {
		appDef := app
		s.mcpServer.AddResource(&mcpsdk.Resource{
			URI:         appDef.URI,
			Name:        appDef.Name,
			Title:       appDef.Title,
			Description: appDef.Description,
			MIMEType:    mcpapps.MIMETypeMCPApp,
			Icons:       BrandIcons(),
			Meta:        mcpapps.ResourceMeta(connectDomains, appDef.PrefersBorder),
		}, func(_ context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
			html := mcpapps.LoadBundleHTML(s.appBundleFS, appDef)
			return &mcpsdk.ReadResourceResult{
				Contents: []*mcpsdk.ResourceContents{
					{
						URI:      req.Params.URI,
						MIMEType: mcpapps.MIMETypeMCPApp,
						Text:     html,
						Meta:     mcpapps.ResourceMeta(connectDomains, appDef.PrefersBorder),
					},
				},
			}, nil
		})
	}

	// Register initial concrete scene resources if OBS is already connected.
	s.syncConcreteSceneResources()
}

func (s *Server) syncConcreteSceneResources() {
	if s.obsMgr == nil {
		return
	}
	ctx := context.Background()
	for _, inst := range s.obsMgr.Names() {
		ctrl, _, err := s.obsMgr.Get(inst)
		if err != nil || !ctrl.IsConnected() {
			continue
		}
		scenes, _, _, err := ctrl.GetSceneList(ctx, "")
		if err != nil {
			continue
		}
		for _, sc := range scenes {
			uri := SceneURI(inst, sc)
			s.mcpServer.AddResource(&mcpsdk.Resource{
				URI:         uri,
				Name:        fmt.Sprintf("%s/%s", inst, sc),
				Title:       fmt.Sprintf("Scene: %s (%s)", sc, inst),
				Description: "Live OBS scene snapshot",
				MIMEType:    "application/json",
				Icons:       BrandIcons(),
			}, s.handleReadSceneResource)
		}
	}
}

func (s *Server) handleSubscribe(_ context.Context, req *mcpsdk.SubscribeRequest) error {
	if req == nil || req.Params == nil || req.Params.URI == "" {
		return fmt.Errorf("subscription URI required")
	}
	s.subMu.Lock()
	s.subscriptions[req.Params.URI]++
	s.subMu.Unlock()
	return nil
}

func (s *Server) handleUnsubscribe(_ context.Context, req *mcpsdk.UnsubscribeRequest) error {
	if req == nil || req.Params == nil || req.Params.URI == "" {
		return nil
	}
	s.subMu.Lock()
	if cur := s.subscriptions[req.Params.URI]; cur <= 1 {
		delete(s.subscriptions, req.Params.URI)
	} else {
		s.subscriptions[req.Params.URI] = cur - 1
	}
	s.subMu.Unlock()
	return nil
}

func parseOBSURI(rawURI, expectedKind string) (instance, name string, err error) {
	u, err := url.Parse(rawURI)
	if err != nil || u.Scheme != "obs" {
		return "", "", fmt.Errorf("invalid obs:// URI %q", rawURI)
	}
	instance = u.Host
	parts := strings.SplitN(strings.TrimPrefix(u.Path, "/"), "/", 2)
	if len(parts) != 2 || parts[0] != expectedKind || parts[1] == "" {
		return "", "", fmt.Errorf("expected obs://{instance}/%s/{name}, got %q", expectedKind, rawURI)
	}
	decoded, err := url.PathUnescape(parts[1])
	if err != nil {
		return "", "", err
	}
	return instance, decoded, nil
}

func (s *Server) handleReadSceneResource(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
	inst, sceneName, err := parseOBSURI(req.Params.URI, "scene")
	if err != nil {
		return nil, err
	}
	ctrl, _, err := s.obsMgr.Get(inst)
	if err != nil {
		return nil, err
	}
	sc, err := ctrl.GetScene(ctx, sceneName)
	if err != nil {
		return nil, err
	}
	_, curProg, curPrev, _ := ctrl.GetSceneList(ctx, "")
	payload, _ := json.MarshalIndent(map[string]any{
		"instance":   inst,
		"scene":      sc,
		"is_program": sc.Name == curProg,
		"is_preview": sc.Name == curPrev,
	}, "", "  ")
	return &mcpsdk.ReadResourceResult{
		Contents: []*mcpsdk.ResourceContents{{
			URI:      req.Params.URI,
			MIMEType: "application/json",
			Text:     string(payload),
		}},
	}, nil
}

func (s *Server) handleReadPresetResource(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
	inst, presetName, err := parseOBSURI(req.Params.URI, "preset")
	if err != nil {
		return nil, err
	}
	p, err := s.db.GetScenePreset(ctx, inst, presetName)
	if err != nil {
		return nil, err
	}
	payload, _ := json.MarshalIndent(p, "", "  ")
	return &mcpsdk.ReadResourceResult{
		Contents: []*mcpsdk.ResourceContents{{
			URI:      req.Params.URI,
			MIMEType: "application/json",
			Text:     string(payload),
		}},
	}, nil
}

func (s *Server) handleReadScreenshotResource(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
	inst, srcName, err := parseOBSURI(req.Params.URI, "screenshot")
	if err != nil {
		return nil, err
	}
	src, err := s.db.GetScreenshotSourceByName(ctx, inst, srcName)
	if err != nil {
		return nil, err
	}
	shot, err := s.db.GetLatestScreenshot(ctx, src.ID)
	if err != nil {
		return nil, err
	}
	return &mcpsdk.ReadResourceResult{
		Contents: []*mcpsdk.ResourceContents{{
			URI:      req.Params.URI,
			MIMEType: shot.MimeType,
			Blob:     shot.ImageData,
		}},
	}, nil
}

func (s *Server) handleReadCanvasResource(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
	inst, canvasUUID, err := parseOBSURI(req.Params.URI, "canvas")
	if err != nil {
		return nil, err
	}
	ctrl, _, err := s.obsMgr.Get(inst)
	if err != nil {
		return nil, err
	}
	scenes, prog, prev, err := ctrl.GetSceneList(ctx, canvasUUID)
	if err != nil {
		return nil, err
	}
	payload, _ := json.MarshalIndent(map[string]any{
		"instance":        inst,
		"canvas_uuid":     canvasUUID,
		"scenes":          scenes,
		"current_program": prog,
		"current_preview": prev,
	}, "", "  ")
	return &mcpsdk.ReadResourceResult{
		Contents: []*mcpsdk.ResourceContents{{
			URI:      req.Params.URI,
			MIMEType: "application/json",
			Text:     string(payload),
		}},
	}, nil
}
