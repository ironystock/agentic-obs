package automation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/obs"
)

// Executor runs individual automation actions against the multi-instance OBS Manager.
type Executor struct {
	obsMgr *obs.Manager
	logger *slog.Logger
}

// NewExecutor creates a new multi-instance action executor.
func NewExecutor(obsMgr *obs.Manager, logger *slog.Logger) *Executor {
	if logger == nil {
		logger = slog.Default()
	}
	return &Executor{
		obsMgr: obsMgr,
		logger: logger.With("component", "automation.executor"),
	}
}

// ExecuteAction runs one action on targetInstance with context cancellation support.
func (e *Executor) ExecuteAction(ctx context.Context, defaultInstance string, action Action, index int) ActionResult {
	start := time.Now()
	res := ActionResult{
		ActionType: action.Type,
		Index:      index,
	}

	target := action.Instance
	if target == "" {
		target = defaultInstance
	}

	err := e.run(ctx, target, action)
	res.DurationMs = time.Since(start).Milliseconds()
	res.Success = err == nil
	if err != nil {
		res.Error = err.Error()
		e.logger.Warn("automation action failed", "index", index, "type", action.Type, "instance", target, "error", err)
	}
	return res
}

func (e *Executor) run(ctx context.Context, instance string, action Action) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if action.Type == ActionTypeDelay {
		return e.delay(ctx, action.Parameters)
	}

	ctrl, _, err := e.obsMgr.Get(instance)
	if err != nil {
		return err
	}

	p := action.Parameters
	switch action.Type {
	case ActionTypeSetScene:
		name, ok := getString(p, "scene_name")
		if !ok {
			return fmt.Errorf("set_scene requires 'scene_name'")
		}
		return ctrl.SetCurrentScene(ctx, name)

	case ActionTypeToggleMute:
		name, ok := getString(p, "input_name")
		if !ok {
			return fmt.Errorf("toggle_mute requires 'input_name'")
		}
		_, err := ctrl.ToggleInputMute(ctx, name)
		return err

	case ActionTypeSetMute:
		name, ok := getString(p, "input_name")
		if !ok {
			return fmt.Errorf("set_mute requires 'input_name'")
		}
		muted, ok := getBool(p, "muted")
		if !ok {
			return fmt.Errorf("set_mute requires 'muted'")
		}
		return ctrl.SetInputMute(ctx, name, muted)

	case ActionTypeSetVolume:
		name, ok := getString(p, "input_name")
		if !ok {
			return fmt.Errorf("set_volume requires 'input_name'")
		}
		db, hasDB := getFloat64(p, "volume_db")
		mul, hasMul := getFloat64(p, "volume_mul")
		if !hasDB && !hasMul {
			return fmt.Errorf("set_volume requires 'volume_db' or 'volume_mul'")
		}
		var dbPtr, mulPtr *float64
		if hasDB {
			dbPtr = &db
		}
		if hasMul {
			mulPtr = &mul
		}
		return ctrl.SetInputVolume(ctx, name, dbPtr, mulPtr)

	case ActionTypeToggleVisibility:
		scene, ok := getString(p, "scene_name")
		if !ok {
			return fmt.Errorf("toggle_visibility requires 'scene_name'")
		}
		id, ok := getInt(p, "source_id")
		if !ok {
			return fmt.Errorf("toggle_visibility requires 'source_id'")
		}
		_, err := ctrl.ToggleSourceVisibility(ctx, scene, id)
		return err

	case ActionTypeSetVisibility:
		scene, ok := getString(p, "scene_name")
		if !ok {
			return fmt.Errorf("set_visibility requires 'scene_name'")
		}
		id, ok := getInt(p, "source_id")
		if !ok {
			return fmt.Errorf("set_visibility requires 'source_id'")
		}
		vis, ok := getBool(p, "visible")
		if !ok {
			return fmt.Errorf("set_visibility requires 'visible'")
		}
		return ctrl.SetSourceVisibility(ctx, scene, id, vis)

	case ActionTypeStartRecording:
		return ctrl.StartRecording(ctx)
	case ActionTypeStopRecording:
		_, err := ctrl.StopRecording(ctx)
		return err
	case ActionTypePauseRecording:
		return ctrl.PauseRecording(ctx)
	case ActionTypeResumeRecording:
		return ctrl.ResumeRecording(ctx)
	case ActionTypeSplitRecording:
		return ctrl.SplitRecordFile(ctx)
	case ActionTypeStartStreaming:
		return ctrl.StartStreaming(ctx)
	case ActionTypeStopStreaming:
		return ctrl.StopStreaming(ctx)
	case ActionTypeToggleVirtualCam:
		_, err := ctrl.ToggleVirtualCam(ctx)
		return err
	case ActionTypeToggleReplayBuffer:
		_, err := ctrl.ToggleReplayBuffer(ctx)
		return err
	case ActionTypeSaveReplay:
		return ctrl.SaveReplayBuffer(ctx)
	case ActionTypeTriggerHotkey:
		name, ok := getString(p, "hotkey_name")
		if !ok {
			return fmt.Errorf("trigger_hotkey requires 'hotkey_name'")
		}
		return ctrl.TriggerHotkey(ctx, name)
	case ActionTypeTriggerTransition:
		return ctrl.TriggerTransition(ctx)
	case ActionTypeSetPreviewScene:
		name, ok := getString(p, "scene_name")
		if !ok {
			return fmt.Errorf("set_preview_scene requires 'scene_name'")
		}
		return ctrl.SetPreviewScene(ctx, name)
	case ActionTypeOBSRaw:
		reqType, ok := getString(p, "request_type")
		if !ok {
			return fmt.Errorf("obs_raw requires 'request_type'")
		}
		data, _ := p["request_data"].(map[string]any)
		_, err := ctrl.CallRaw(ctx, reqType, data)
		return err
	default:
		return fmt.Errorf("unknown action type %q", action.Type)
	}
}

func (e *Executor) delay(ctx context.Context, params map[string]any) error {
	ms, ok := getInt(params, "delay_ms")
	if !ok {
		return fmt.Errorf("delay requires 'delay_ms'")
	}
	if ms < 0 {
		return fmt.Errorf("delay_ms must be non-negative")
	}
	const maxDelayMs = 5 * 60 * 1000
	if ms > maxDelayMs {
		ms = maxDelayMs
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func getString(m map[string]any, k string) (string, bool) {
	if m == nil {
		return "", false
	}
	v, ok := m[k].(string)
	return v, ok && v != ""
}

func getBool(m map[string]any, k string) (bool, bool) {
	if m == nil {
		return false, false
	}
	v, ok := m[k].(bool)
	return v, ok
}

func getFloat64(m map[string]any, k string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	switch v := m[k].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func getInt(m map[string]any, k string) (int, bool) {
	if m == nil {
		return 0, false
	}
	switch v := m[k].(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case int64:
		return int(v), true
	default:
		return 0, false
	}
}
