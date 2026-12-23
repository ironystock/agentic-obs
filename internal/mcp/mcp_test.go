package mcp

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/mcpapps"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/screenshot"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupMCPTest(t *testing.T, elicitHandler func(context.Context, *mcpsdk.ElicitRequest) (*mcpsdk.ElicitResult, error)) (*Server, *mcpsdk.ClientSession, *obs.FakeController) {
	t.Helper()
	ctx := context.Background()

	db, err := storage.Open(ctx, storage.Options{Path: filepath.Join(t.TempDir(), "mcp.sqlite")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	bus := obs.NewEventBus()
	fakeDefault := obs.NewFakeController("default", bus)
	fakeStream := obs.NewFakeController("stream-pc", bus)
	obsMgr := obs.NewManagerWithControllers("default", map[string]obs.Controller{
		"default":   fakeDefault,
		"stream-pc": fakeStream,
	}, bus, nil)

	autoEng := automation.NewEngine(db, obsMgr, automation.Options{})
	require.NoError(t, autoEng.Start(ctx))
	t.Cleanup(autoEng.Stop)

	shotMgr := screenshot.NewManager(obsMgr, db, screenshot.Options{})
	require.NoError(t, shotMgr.Start(ctx))
	t.Cleanup(shotMgr.Stop)

	cfg := config.Default()
	srv, err := NewServer(Options{
		Config:        cfg,
		OBSMgr:        obsMgr,
		DB:            db,
		Automation:    autoEng,
		ScreenshotMgr: shotMgr,
	})
	require.NoError(t, err)
	srv.Start(ctx)
	t.Cleanup(srv.Stop)

	ct, st := mcpsdk.NewInMemoryTransports()
	ss, err := srv.SDKServer().Connect(ctx, st, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })

	clientOpts := &mcpsdk.ClientOptions{}
	if elicitHandler != nil {
		clientOpts.ElicitationHandler = elicitHandler
	}
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, clientOpts)
	require.NoError(t, mcpsdk.AddSendingCustomMethod[*SkillsListParams, *SkillsListResult](client, "skills/list"))
	require.NoError(t, mcpsdk.AddSendingCustomMethod[*TaskGetParams, *TaskResponse](client, "tasks/get"))
	require.NoError(t, mcpsdk.AddSendingCustomMethod[*TaskListParams, *TaskListResponse](client, "tasks/list"))
	require.NoError(t, mcpsdk.AddSendingCustomMethod[*TaskCancelParams, *TaskResponse](client, "tasks/cancel"))

	cs, err := client.Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })

	return srv, cs, fakeDefault
}

func TestHybridToolsAnnotationsAndDynamicToggle(t *testing.T) {
	ctx := context.Background()
	srv, cs, _ := setupMCPTest(t, nil)

	toolsResp, err := cs.ListTools(ctx, nil)
	require.NoError(t, err)
	assert.Len(t, toolsResp.Tools, 14)

	// Verify MCP Apps binding & ReadOnly annotation on obs_status.
	var statusTool *mcpsdk.Tool
	for _, tl := range toolsResp.Tools {
		if tl.Name == "obs_status" {
			statusTool = tl
			break
		}
	}
	require.NotNil(t, statusTool)
	require.NotNil(t, statusTool.Annotations)
	assert.True(t, statusTool.Annotations.ReadOnlyHint)
	uiMeta, ok := statusTool.Meta["ui"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, mcpapps.URIStatusDashboard, uiMeta["resourceUri"])

	// Dynamically disable code_mode group -> obs_search & obs_execute actually removed!
	require.NoError(t, srv.SetToolGroup("code_mode", false))
	toolsAfter, err := cs.ListTools(ctx, nil)
	require.NoError(t, err)
	assert.Len(t, toolsAfter.Tools, 12)
}

func TestCodeModeAndFormElicitationGuard(t *testing.T) {
	ctx := context.Background()
	elicitCalled := false
	_, cs, _ := setupMCPTest(t, func(_ context.Context, req *mcpsdk.ElicitRequest) (*mcpsdk.ElicitResult, error) {
		elicitCalled = true
		return &mcpsdk.ElicitResult{Action: "decline"}, nil
	})

	// Search catalog
	searchRes, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name:      "obs_search",
		Arguments: map[string]any{"query": "canvas"},
	})
	require.NoError(t, err)
	assert.False(t, searchRes.IsError)

	// Execute safe script
	execRes, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "obs_execute",
		Arguments: map[string]any{
			"code": `return obs.call("GetCanvasList", {});`,
		},
	})
	require.NoError(t, err)
	assert.False(t, execRes.IsError)

	// Attempting StartStream inside Code Mode must hit Form Elicitation guard and decline!
	deniedRes, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "obs_execute",
		Arguments: map[string]any{
			"code": `return obs.call("StartStream", {});`,
		},
	})
	require.NoError(t, err)
	assert.True(t, elicitCalled)
	assert.True(t, deniedRes.IsError)
}

func TestSkillsOverMCPExtension(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	res, err := mcpsdk.CallCustomMethod[*SkillsListParams, *SkillsListResult](ctx, cs, "skills/list", &SkillsListParams{})
	require.NoError(t, err)
	require.Len(t, res.Skills, 5, "expected all 5 embedded OBS Agent Skills")
	assert.NotEmpty(t, res.Skills[0].Files[0].SHA256)

	// Read actual SKILL.md via skill:// resource URI.
	readRes, err := cs.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: res.Skills[0].URI})
	require.NoError(t, err)
	require.Len(t, readRes.Contents, 1)
	assert.Contains(t, readRes.Contents[0].Text, "---")
}

func TestDurableTasksExtension(t *testing.T) {
	ctx := context.Background()
	_, cs, _ := setupMCPTest(t, nil)

	// Create an automation rule and trigger it asynchronously as a durable MCP Task.
	createRes, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "obs_automation",
		Arguments: map[string]any{
			"action":       "create",
			"name":         "delayed-switch",
			"trigger_type": "manual",
			"actions": []map[string]any{
				{"type": "delay", "parameters": map[string]any{"delay_ms": 50}},
				{"type": "set_scene", "parameters": map[string]any{"scene_name": "BRB"}},
			},
		},
	})
	require.NoError(t, err)
	assert.False(t, createRes.IsError)

	trigRes, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "obs_automation",
		Arguments: map[string]any{
			"action": "trigger",
			"name":   "delayed-switch",
			"async":  true,
		},
	})
	require.NoError(t, err)
	assert.False(t, trigRes.IsError)

	// List tasks via custom JSON-RPC method tasks/list.
	listRes, err := mcpsdk.CallCustomMethod[*TaskListParams, *TaskListResponse](ctx, cs, "tasks/list", &TaskListParams{})
	require.NoError(t, err)
	require.Len(t, listRes.Tasks, 1)
	taskID := listRes.Tasks[0].ID

	// Poll tasks/get until completed.
	require.Eventually(t, func() bool {
		getRes, err := mcpsdk.CallCustomMethod[*TaskGetParams, *TaskResponse](ctx, cs, "tasks/get", &TaskGetParams{TaskID: taskID})
		return err == nil && getRes.Task != nil && getRes.Task.Status == storage.TaskStatusCompleted
	}, 2*time.Second, 20*time.Millisecond)
}

func TestMCPAppsResourcesAndCompletionsAndStreamableHTTP(t *testing.T) {
	ctx := context.Background()
	srv, cs, _ := setupMCPTest(t, nil)

	// Read MCP App resource
	appRes, err := cs.ReadResource(ctx, &mcpsdk.ReadResourceParams{URI: mcpapps.URIAudioMixer})
	require.NoError(t, err)
	require.Len(t, appRes.Contents, 1)
	assert.Equal(t, mcpapps.MIMETypeMCPApp, appRes.Contents[0].MIMEType)

	// Completion with CompleteContext
	comp, err := cs.Complete(ctx, &mcpsdk.CompleteParams{
		Ref:      &mcpsdk.CompleteReference{Type: "ref/prompt", Name: "visual-check"},
		Argument: mcpsdk.CompleteParamsArgument{Name: "scene_name", Value: "Gam"},
		Context:  &mcpsdk.CompleteContext{Arguments: map[string]string{"instance": "default"}},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"Gaming"}, comp.Completion.Values)

	// Server Card verification
	card := srv.ServerCard()
	assert.Equal(t, "2026-07-28", card.ProtocolVersion)
	assert.Contains(t, card.Extensions, mcpapps.ExtensionID)
	assert.Contains(t, card.Extensions, SkillsExtensionID)
	assert.Contains(t, card.Extensions, TasksExtensionID)

	// Streamable HTTP round-trip via httptest!
	ts := httptest.NewServer(srv.StreamableHTTPHandler())
	defer ts.Close()

	httpClient := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "http-test", Version: "1.0.0"}, nil)
	httpSession, err := httpClient.Connect(ctx, &mcpsdk.StreamableClientTransport{Endpoint: ts.URL}, nil)
	require.NoError(t, err)
	defer httpSession.Close()

	httpTools, err := httpSession.ListTools(ctx, nil)
	require.NoError(t, err)
	assert.Len(t, httpTools.Tools, 14)
}
