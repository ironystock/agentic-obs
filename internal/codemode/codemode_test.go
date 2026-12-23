package codemode

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupCodeModeTest(t *testing.T) (*Sandbox, *obs.FakeController) {
	t.Helper()
	db, err := storage.Open(context.Background(), storage.Options{Path: filepath.Join(t.TempDir(), "cm.sqlite")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	bus := obs.NewEventBus()
	fake := obs.NewFakeController("default", bus)
	mgr := obs.NewManagerWithControllers("default", map[string]obs.Controller{"default": fake}, bus, nil)
	sb := NewSandbox(SandboxOptions{
		OBSMgr:   mgr,
		DB:       db,
		Timeout:  500 * time.Millisecond,
		MaxCalls: 10,
	})
	return sb, fake
}

func TestSearchCatalog(t *testing.T) {
	res := Search("canvas", "", 10)
	require.NotEmpty(t, res)
	foundCanvas := false
	for _, e := range res {
		if e.Name == "GetCanvasList" {
			foundCanvas = true
		}
	}
	assert.True(t, foundCanvas)

	helpers := Search("batch", "CodeMode", 10)
	require.NotEmpty(t, helpers)
	assert.Equal(t, "obs.batch", helpers[0].Name)
}

func TestSandboxExecutesBatchAndCapturesLogs(t *testing.T) {
	sb, fake := setupCodeModeTest(t)
	res, err := sb.Execute(context.Background(), ExecuteRequest{
		Code: `
			console.log("starting batch");
			const r1 = obs.call("GetSceneList", {});
			const batch = obs.batch([
				{ requestType: "GetCanvasList" },
				{ requestType: "GetInputList" }
			], true);
			return { sceneResp: r1.ok, batchCount: batch.length };
		`,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"starting batch"}, res.Logs)
	assert.Len(t, res.Calls, 3)
	assert.Len(t, fake.RawCalls(), 3)

	m, ok := res.Result.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, m["sceneResp"])
	assert.Equal(t, int64(2), m["batchCount"])
}

func TestSandboxDestructiveGuardAndDryRun(t *testing.T) {
	sb, fake := setupCodeModeTest(t)

	// Guard blocks StartStream.
	_, err := sb.Execute(context.Background(), ExecuteRequest{
		Code: `obs.call("StartStream", {});`,
		Guard: func(ctx context.Context, instance, requestType string, params map[string]any) error {
			return errors.New("denied by user")
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "denied by user")
	assert.Empty(t, fake.RawCalls())

	// DryRun records call without touching OBS or invoking destructive side effects.
	dry, err := sb.Execute(context.Background(), ExecuteRequest{
		Code:   `return obs.call("StartStream", {});`,
		DryRun: true,
	})
	require.NoError(t, err)
	assert.True(t, dry.DryRun)
	assert.Len(t, dry.Calls, 1)
	assert.Empty(t, fake.RawCalls())
}

func TestSandboxTimeoutAndCallBudget(t *testing.T) {
	sb, _ := setupCodeModeTest(t)

	// Infinite loop must be interrupted by timeout.
	_, err := sb.Execute(context.Background(), ExecuteRequest{
		Code: `while (true) {}`,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "timed out")

	// Exceeding MaxCalls (10) must fail cleanly.
	_, err = sb.Execute(context.Background(), ExecuteRequest{
		Code: `for (let i = 0; i < 20; i++) { obs.call("GetVersion", {}); }`,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "call budget exceeded")
}
