package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(context.Background(), Options{Path: filepath.Join(t.TempDir(), "test.sqlite")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestMigrationsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "migrate.sqlite")

	db1, err := Open(ctx, Options{Path: path})
	require.NoError(t, err)
	v, err := db1.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, v)
	require.NoError(t, db1.Close())

	db2, err := Open(ctx, Options{Path: path})
	require.NoError(t, err)
	defer db2.Close()
	v2, err := db2.SchemaVersion(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, v2)
}

func TestPresetsMultiInstance(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	_, err := db.CreateScenePreset(ctx, ScenePreset{
		Instance:  "default",
		Name:      "gaming-cam",
		SceneName: "Gaming",
		Sources:   []SourceState{{Name: "Webcam", Visible: true}},
	})
	require.NoError(t, err)

	// Same preset name allowed on a different OBS instance.
	_, err = db.CreateScenePreset(ctx, ScenePreset{
		Instance:  "stream-pc",
		Name:      "gaming-cam",
		SceneName: "Gaming",
		Sources:   []SourceState{{Name: "Webcam", Visible: false}},
	})
	require.NoError(t, err)

	p1, err := db.GetScenePreset(ctx, "default", "gaming-cam")
	require.NoError(t, err)
	assert.True(t, p1.Sources[0].Visible)

	p2, err := db.GetScenePreset(ctx, "stream-pc", "gaming-cam")
	require.NoError(t, err)
	assert.False(t, p2.Sources[0].Visible)

	all, err := db.ListScenePresets(ctx, "", "")
	require.NoError(t, err)
	assert.Len(t, all, 2)

	require.NoError(t, db.RenameScenePreset(ctx, "default", "gaming-cam", "gaming-v2"))
	require.NoError(t, db.DeleteScenePreset(ctx, "default", "gaming-v2"))
}

func TestScreenshotsBinaryBLOB(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	srcID, err := db.CreateScreenshotSource(ctx, ScreenshotSource{
		Instance:    "default",
		Name:        "program-feed",
		SourceName:  "Gaming",
		CadenceMs:   2000,
		ImageFormat: "png",
		Enabled:     true,
	})
	require.NoError(t, err)

	payload1 := []byte{0x89, 0x50, 0x4e, 0x47, 0x01}
	payload2 := []byte{0x89, 0x50, 0x4e, 0x47, 0x02}
	_, err = db.SaveScreenshot(ctx, Screenshot{SourceID: srcID, ImageData: payload1, MimeType: "image/png"})
	require.NoError(t, err)
	_, err = db.SaveScreenshot(ctx, Screenshot{SourceID: srcID, ImageData: payload2, MimeType: "image/png"})
	require.NoError(t, err)

	latest, err := db.GetLatestScreenshot(ctx, srcID)
	require.NoError(t, err)
	assert.Equal(t, payload2, latest.ImageData)
	assert.Equal(t, len(payload2), latest.SizeBytes)

	deleted, err := db.DeleteOldScreenshots(ctx, srcID, 1)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)
}

func TestActionHistoryAndStats(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	_, err := db.RecordAction(ctx, ActionRecord{
		Instance:   "default",
		Action:     "switch scene",
		ToolName:   "obs_scenes",
		Success:    true,
		DurationMs: 12,
	})
	require.NoError(t, err)
	_, err = db.RecordAction(ctx, ActionRecord{
		Instance:   "default",
		Action:     "mute mic",
		ToolName:   "obs_audio",
		Success:    false,
		DurationMs: 8,
	})
	require.NoError(t, err)

	stats, err := db.GetActionStats(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(2), stats.TotalActions)
	assert.Equal(t, int64(1), stats.SuccessfulActions)
	assert.Equal(t, int64(1), stats.FailedActions)
	assert.InDelta(t, 10.0, stats.AvgDurationMs, 0.01)

	actions, err := db.ListRecentActions(ctx, "obs_scenes", 10)
	require.NoError(t, err)
	assert.Len(t, actions, 1)
}

func TestAutomationAndTasks(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	ruleID, err := db.CreateAutomationRule(ctx, AutomationRule{
		Instance:    "default",
		Name:        "mute-on-brb",
		Enabled:     true,
		TriggerType: TriggerTypeEvent,
		TriggerConfig: map[string]any{
			"event_type": "scene_changed",
		},
		Actions: []RuleAction{
			{Type: "set_mute", Parameters: map[string]any{"input_name": "Mic", "muted": true}},
		},
	})
	require.NoError(t, err)

	execID, err := db.RecordRuleExecution(ctx, RuleExecution{
		RuleID:      ruleID,
		RuleName:    "mute-on-brb",
		TriggerType: TriggerTypeEvent,
		Status:      ExecutionStatusRunning,
	})
	require.NoError(t, err)
	require.NoError(t, db.CompleteRuleExecution(ctx, execID, ExecutionStatusCompleted, []ActionResult{{ActionType: "set_mute", Success: true}}, "", 15))

	rule, err := db.GetAutomationRuleByName(ctx, "mute-on-brb")
	require.NoError(t, err)
	assert.Equal(t, int64(1), rule.RunCount)

	_, err = db.ClearOldRuleExecutions(ctx, 24*time.Hour)
	require.NoError(t, err)

	// Durable MCP Task
	require.NoError(t, db.CreateTask(ctx, MCPTask{
		ID:       "task-1",
		Kind:     "automation_rule",
		Instance: "default",
		Status:   TaskStatusWorking,
		Message:  "Running rule",
	}))
	require.NoError(t, db.UpdateTask(ctx, "task-1", TaskStatusCompleted, 1.0, "Done", `{"ok":true}`, ""))
	task, err := db.GetTask(ctx, "task-1")
	require.NoError(t, err)
	assert.Equal(t, TaskStatusCompleted, task.Status)
	assert.NotNil(t, task.CompletedAt)

	tasks, err := db.ListTasks(ctx, TaskStatusCompleted, 10)
	require.NoError(t, err)
	assert.Len(t, tasks, 1)
}
