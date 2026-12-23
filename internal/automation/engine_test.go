package automation

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupAutomationTest(t *testing.T) (*Engine, *storage.DB, *obs.FakeController, *obs.EventBus) {
	t.Helper()
	ctx := context.Background()
	db, err := storage.Open(ctx, storage.Options{Path: filepath.Join(t.TempDir(), "auto.sqlite")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	bus := obs.NewEventBus()
	fake := obs.NewFakeController("default", bus)
	mgr := obs.NewManagerWithControllers("default", map[string]obs.Controller{"default": fake}, bus, nil)
	eng := NewEngine(db, mgr, Options{
		ExecutionRetention:     24 * time.Hour,
		RetentionSweepInterval: time.Hour,
		EventBufferSize:        32,
	})
	return eng, db, fake, bus
}

func TestEngineEventTriggerAndCooldownConcurrency(t *testing.T) {
	ctx := context.Background()
	eng, db, fake, bus := setupAutomationTest(t)

	_, err := db.CreateAutomationRule(ctx, storage.AutomationRule{
		Instance:    "default",
		Name:        "mute-on-brb",
		Enabled:     true,
		TriggerType: TriggerTypeEvent,
		TriggerConfig: map[string]any{
			"event_type":   string(obs.EventSceneChanged),
			"event_filter": map[string]any{"scene_name": "BRB"},
		},
		Actions: []Action{
			{Type: ActionTypeSetMute, Parameters: map[string]any{"input_name": "Mic/Aux", "muted": true}},
		},
		CooldownMs: 2000,
	})
	require.NoError(t, err)

	require.NoError(t, eng.Start(ctx))
	defer eng.Stop()

	// Blast 10 concurrent matching events; dispatch-time cooldown must allow exactly 1 run.
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			bus.Publish(obs.Event{
				Instance: "default",
				Type:     obs.EventSceneChanged,
				Data:     map[string]any{"scene_name": "BRB"},
			})
		}()
	}
	wg.Wait()

	require.Eventually(t, func() bool {
		muted, _ := fake.GetInputMute(ctx, "Mic/Aux")
		return muted
	}, time.Second, 15*time.Millisecond)

	eng.Stop()

	execs, err := db.ListRuleExecutions(ctx, 0, 20)
	require.NoError(t, err)
	assert.Len(t, execs, 1)
	assert.Equal(t, storage.ExecutionStatusCompleted, execs[0].Status)
}

func TestEngineOnErrorStopHaltsChain(t *testing.T) {
	ctx := context.Background()
	eng, db, fake, _ := setupAutomationTest(t)

	_, err := db.CreateAutomationRule(ctx, storage.AutomationRule{
		Instance:    "default",
		Name:        "stop-on-fail",
		Enabled:     true,
		TriggerType: TriggerTypeManual,
		Actions: []Action{
			{Type: ActionTypeSetScene, Parameters: map[string]any{"scene_name": "DoesNotExist"}, OnError: ActionErrorStop},
			{Type: ActionTypeSetMute, Parameters: map[string]any{"input_name": "Mic/Aux", "muted": true}},
		},
	})
	require.NoError(t, err)

	res, err := eng.ExecuteRuleByName(ctx, "stop-on-fail", nil)
	require.NoError(t, err)
	assert.Equal(t, storage.ExecutionStatusFailed, res.Status)
	assert.Len(t, res.ActionResults, 1)

	muted, err := fake.GetInputMute(ctx, "Mic/Aux")
	require.NoError(t, err)
	assert.False(t, muted, "second action must not execute after OnError=stop")
}

func TestEngineContextCancelsDelay(t *testing.T) {
	ctx := context.Background()
	eng, db, _, _ := setupAutomationTest(t)

	_, err := db.CreateAutomationRule(ctx, storage.AutomationRule{
		Instance:    "default",
		Name:        "slow-macro",
		Enabled:     true,
		TriggerType: TriggerTypeManual,
		Actions: []Action{
			{Type: ActionTypeDelay, Parameters: map[string]any{"delay_ms": 5000}},
		},
	})
	require.NoError(t, err)

	runCtx, cancel := context.WithTimeout(ctx, 40*time.Millisecond)
	defer cancel()

	res, err := eng.ExecuteRuleByName(runCtx, "slow-macro", nil)
	require.NoError(t, err)
	assert.Equal(t, storage.ExecutionStatusCancelled, res.Status)
}
