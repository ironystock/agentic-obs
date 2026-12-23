package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agenticobs "github.com/ironystock/agentic-obs/v2"
	"github.com/ironystock/agentic-obs/v2/internal/automation"
	"github.com/ironystock/agentic-obs/v2/internal/buildinfo"
	"github.com/ironystock/agentic-obs/v2/internal/config"
	"github.com/ironystock/agentic-obs/v2/internal/mcp"
	"github.com/ironystock/agentic-obs/v2/internal/mcpapps"
	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupWebTest(t *testing.T, authToken string) (*Server, *httptest.Server, *obs.EventBus, *config.MemorySecretStore, *storage.DB) {
	t.Helper()
	ctx := context.Background()

	db, err := storage.Open(ctx, storage.Options{Path: filepath.Join(t.TempDir(), "web.sqlite")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	bus := obs.NewEventBus()
	fake := obs.NewFakeController("default", bus)
	obsMgr := obs.NewManagerWithControllers("default", map[string]obs.Controller{"default": fake}, bus, nil)

	autoEng := automation.NewEngine(db, obsMgr, automation.Options{})
	require.NoError(t, autoEng.Start(ctx))
	t.Cleanup(autoEng.Stop)

	cfg := config.Default()
	cfg.Web.AuthToken = authToken
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	secrets := config.NewMemorySecretStore()

	mcpSrv, err := mcp.NewServer(mcp.Options{
		Config:      cfg,
		OBSMgr:      obsMgr,
		DB:          db,
		Automation:  autoEng,
		AppBundleFS: AppsFS(),
	})
	require.NoError(t, err)
	mcpSrv.Start(ctx)
	t.Cleanup(mcpSrv.Stop)

	srv := NewServer(Options{
		Config:     cfg,
		ConfigPath: cfgPath,
		Secrets:    secrets,
		OBSMgr:     obsMgr,
		DB:         db,
		Automation: autoEng,
		MCPServer:  mcpSrv,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	return srv, ts, bus, secrets, db
}

func TestEmbeddedDistAndMCPAppsBundles(t *testing.T) {
	appsFS := AppsFS()
	for _, app := range mcpapps.AllApps() {
		html := mcpapps.LoadBundleHTML(appsFS, app)
		assert.Contains(t, html, `data-mcp-app="`+app.Slug+`"`, "expected real Vite single-file bundle for %s", app.Slug)
		assert.True(t, strings.Contains(html, "data:image/svg+xml"), "%s should embed its logo", app.Slug)
		assert.True(t, strings.Contains(html, "data:font/woff2;base64"), "%s should embed its fonts", app.Slug)
	}
}

func TestTallyAssets(t *testing.T) {
	_, ts, _, _, _ := setupWebTest(t, "test-token")
	get := func(path, mime string) []byte {
		t.Helper()
		resp, err := http.Get(ts.URL + path)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Header.Get("Content-Type"), mime)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return body
	}

	for _, name := range []string{"favicon.svg", "logo.svg"} {
		want, err := agenticobs.BrandFS.ReadFile("design/" + name)
		require.NoError(t, err)
		assert.Equal(t, want, get("/"+name, "image/svg+xml"))
		if name == "favicon.svg" {
			icons := mcp.BrandIcons()
			require.NotEmpty(t, icons)
			for _, icon := range icons {
				assert.Equal(t, "data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString(want), icon.Source)
			}
		}
	}
	setup := string(get("/setup", "text/html"))
	assert.Contains(t, setup, `src="/logo.svg"`)
	assert.Contains(t, setup, `href="/favicon.svg"`)
	assert.Contains(t, string(get("/", "text/html")), `href="/favicon.svg"`)
}

func TestWebRESTHealthServerCardDocsAndActions(t *testing.T) {
	_, ts, _, _, db := setupWebTest(t, "")

	// 1. Health & Server Card
	resp, err := http.Get(ts.URL + "/health")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	resp, err = http.Get(ts.URL + "/.well-known/mcp/server-card.json")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var card map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&card))
	_ = resp.Body.Close()
	assert.Equal(t, "2026-07-28", card["protocolVersion"])
	assert.Equal(t, buildinfo.ProductTitle, card["title"])

	// 2. SPA index.html
	resp, err = http.Get(ts.URL + "/")
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(body), "agentic-obs")

	// 3. Status, Scenes, Thumbnail, Audio, Docs
	resp, err = http.Get(ts.URL + "/api/v1/status")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	resp, err = http.Get(ts.URL + "/api/v1/scenes?instance=default")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	resp, err = http.Get(ts.URL + "/api/v1/scenes/Gaming/thumbnail?instance=default")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, strings.HasPrefix(resp.Header.Get("Content-Type"), "image/"))
	_ = resp.Body.Close()

	resp, err = http.Get(ts.URL + "/api/v1/docs/README")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	// 4. POST /api/v1/actions -> switches scene & records history
	resp, err = http.Post(ts.URL+"/api/v1/actions", "application/json", bytes.NewBufferString(`{"type":"set_scene","scene_name":"BRB"}`))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	// 5. Raw binary screenshot serving & path traversal rejection
	srcID, err := db.CreateScreenshotSource(context.Background(), storage.ScreenshotSource{
		Instance: "default", Name: "main-cam", SourceName: "Gaming",
	})
	require.NoError(t, err)
	_, err = db.SaveScreenshot(context.Background(), storage.Screenshot{
		SourceID: srcID, ImageData: []byte{0x89, 'P', 'N', 'G'}, MimeType: "image/png",
	})
	require.NoError(t, err)

	resp, err = http.Get(ts.URL + "/screenshot/main-cam")
	require.NoError(t, err)
	imgBytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "image/png", resp.Header.Get("Content-Type"))
	assert.Equal(t, []byte{0x89, 'P', 'N', 'G'}, imgBytes)

	resp, err = http.Get(ts.URL + "/screenshot/..%2Fsecret")
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	_ = resp.Body.Close()
}

func TestWebSSEEventsStreamAndStreamableHTTPMCP(t *testing.T) {
	_, ts, bus, _, _ := setupWebTest(t, "")

	// Verify SSE pushes live EventBus updates
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/events", nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	reader := bufio.NewReader(resp.Body)
	// Read initial connected event
	line, err := reader.ReadString('\n')
	require.NoError(t, err)
	assert.Contains(t, line, "event: connected")

	// Publish live OBS event and assert it arrives on SSE stream
	go func() {
		time.Sleep(30 * time.Millisecond)
		bus.Publish(obs.Event{Type: obs.EventSceneChanged, Instance: "default", Data: map[string]any{"scene_name": "Outro"}})
	}()

	found := false
	for range 10 {
		l, rerr := reader.ReadString('\n')
		if rerr != nil {
			break
		}
		if strings.Contains(l, "Outro") {
			found = true
			break
		}
	}
	assert.True(t, found, "expected live OBS event on SSE stream")

	// Verify /mcp Streamable HTTP endpoint accepts a real go-sdk MCP client!
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "web-mcp-test", Version: "1.0.0"}, nil)
	cs, err := client.Connect(context.Background(), &mcpsdk.StreamableClientTransport{Endpoint: ts.URL + "/mcp"}, nil)
	require.NoError(t, err)
	defer cs.Close()

	tools, err := cs.ListTools(context.Background(), nil)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(tools.Tools), 12)
}

func TestSetupPageSavesToKeyringAndBearerAuthProtection(t *testing.T) {
	_, ts, _, secrets, _ := setupWebTest(t, "top-secret-token")

	// Unauthenticated API call rejected
	resp, err := http.Get(ts.URL + "/api/v1/status")
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	_ = resp.Body.Close()

	// Authenticated API call succeeds
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/status", nil)
	req.Header.Set("Authorization", "Bearer top-secret-token")
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	_ = resp.Body.Close()

	// /setup POST writes OBS password directly to OS keyring store (never LLM)
	form := url.Values{
		"instance": {"default"},
		"host":     {"127.0.0.1"},
		"port":     {"4455"},
		"scheme":   {"ws"},
		"password": {"my-keyring-pw"},
	}
	resp, err = http.PostForm(ts.URL+"/setup", form)
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(body), "Saved instance")

	stored, err := secrets.Get(config.KeyringUserForInstance("default"))
	require.NoError(t, err)
	assert.Equal(t, "my-keyring-pw", stored)
}
