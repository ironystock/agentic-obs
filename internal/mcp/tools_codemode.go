package mcp

import (
	"context"
	"fmt"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/codemode"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// SearchInput defines parameters for Code Mode `obs_search`.
type SearchInput struct {
	Query    string `json:"query,omitempty" jsonschema:"Natural language or OBS request keyword (e.g. 'filter', 'transform', 'media', 'vendor', 'deinterlace', 'canvas')"`
	Category string `json:"category,omitempty" jsonschema:"Optional category filter (e.g. Inputs, SceneItems, Filters, Transitions, MediaInputs, Canvases, Config, General, CodeMode)"`
	Limit    int    `json:"limit,omitempty" jsonschema:"Max entries to return (default 20, max 100)"`
}

// SearchOutput returns discovered obs-websocket v5.7+ requests and helper signatures.
type SearchOutput struct {
	Matches    []codemode.CatalogEntry `json:"matches"`
	Categories []string                `json:"categories"`
	TotalFound int                     `json:"total_found"`
}

// ExecuteInput defines parameters for Code Mode `obs_execute`.
type ExecuteInput struct {
	Code     string `json:"code" jsonschema:"JavaScript body to run inside the isolated pure-Go sandbox. Has access to obs.call(type, params?, instance?), obs.batch(reqs, haltOnFailure?, instance?), obs.instances(), obs.presets.*, obs.automation.*, obs.screenshots.*, obs.sleep(ms), and console.log(). Use 'return ...' to return structured data."`
	Instance string `json:"instance,omitempty" jsonschema:"Optional default OBS instance name for calls inside this script"`
	DryRun   bool   `json:"dry_run,omitempty" jsonschema:"When true, traces planned obs.call/helper invocations without mutating OBS"`
}

func (s *Server) codeModeToolSpecs() []registeredTool {
	return []registeredTool{
		{
			name:  "obs_search",
			group: "code_mode",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_search",
					Title:       "Search OBS API Catalog (Code Mode)",
					Description: "Search all ~140+ obs-websocket v5.7+ requests (scene items, transforms, filters, media inputs, video settings, profiles, deinterlace, canvases, vendor plugins) and agentic-obs helpers to discover exact signatures for obs_execute.",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "Search OBS API Catalog",
						ReadOnlyHint:    true,
						DestructiveHint: boolPtr(false),
						IdempotentHint:  true,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleCodeModeSearch)
			},
		},
		{
			name:  "obs_execute",
			group: "code_mode",
			register: func() {
				mcpsdk.AddTool(s.mcpServer, &mcpsdk.Tool{
					Name:        "obs_execute",
					Title:       "Execute Sandboxed OBS Script (Code Mode)",
					Description: "Run JavaScript inside an isolated pure-Go sandbox (no filesystem/network/secrets) to compose multi-step OBS operations, layouts, filters, media playback, vendor plugin calls, and batches in a single turn. Destructive OBS requests automatically trigger user confirmation.",
					Icons:       BrandIcons(),
					Annotations: &mcpsdk.ToolAnnotations{
						Title:           "Execute OBS Script",
						ReadOnlyHint:    false,
						DestructiveHint: boolPtr(true),
						IdempotentHint:  false,
						OpenWorldHint:   boolPtr(false),
					},
				}, s.handleCodeModeExecute)
			},
		},
	}
}

func (s *Server) handleCodeModeSearch(_ context.Context, _ *mcpsdk.CallToolRequest, in SearchInput) (*mcpsdk.CallToolResult, SearchOutput, error) {
	matches := codemode.Search(in.Query, in.Category, in.Limit)
	return nil, SearchOutput{
		Matches:    matches,
		Categories: codemode.Categories(),
		TotalFound: len(matches),
	}, nil
}

func (s *Server) handleCodeModeExecute(ctx context.Context, req *mcpsdk.CallToolRequest, in ExecuteInput) (*mcpsdk.CallToolResult, *codemode.ExecuteResult, error) {
	start := time.Now()
	inst := in.Instance
	if inst == "" && s.obsMgr != nil {
		inst = s.obsMgr.DefaultInstance()
	}

	var pendingInput *mcpsdk.CallToolResult
	res, err := s.sandbox.Execute(ctx, codemode.ExecuteRequest{
		Code:     in.Code,
		Instance: inst,
		DryRun:   in.DryRun,
		Guard: func(_ context.Context, targetInst, requestType string, _ map[string]any) error {
			ok, needsInput := s.ConfirmDestructive(
				req,
				"confirm_"+requestType,
				fmt.Sprintf("Code Mode script wants to execute destructive OBS request %q on instance %q. Allow?", requestType, targetInst),
			)
			if needsInput != nil {
				pendingInput = needsInput
				return fmt.Errorf("awaiting user confirmation for %q", requestType)
			}
			if !ok {
				return fmt.Errorf("destructive request %q denied by user", requestType)
			}
			return nil
		},
	})
	if pendingInput != nil {
		return pendingInput, nil, nil
	}

	s.recordAction(inst, "obs_execute", "execute", map[string]any{"dry_run": in.DryRun, "code_len": len(in.Code)}, res, err == nil, time.Since(start))
	if err != nil {
		return nil, res, err
	}
	return nil, res, nil
}
