// Package automation provides multi-instance event-triggered and cron-scheduled
// OBS Studio automation rules with cooldown enforcement, graceful shutdown, and retention sweeps.
package automation

import (
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
)

const (
	TriggerTypeEvent    = storage.TriggerTypeEvent
	TriggerTypeSchedule = storage.TriggerTypeSchedule
	TriggerTypeManual   = storage.TriggerTypeManual

	ActionErrorContinue = "continue"
	ActionErrorStop     = "stop"

	ActionTypeSetScene           = "set_scene"
	ActionTypeToggleMute         = "toggle_mute"
	ActionTypeSetMute            = "set_mute"
	ActionTypeSetVolume          = "set_volume"
	ActionTypeToggleVisibility   = "toggle_visibility"
	ActionTypeSetVisibility      = "set_visibility"
	ActionTypeStartRecording     = "start_recording"
	ActionTypeStopRecording      = "stop_recording"
	ActionTypePauseRecording     = "pause_recording"
	ActionTypeResumeRecording    = "resume_recording"
	ActionTypeSplitRecording     = "split_recording"
	ActionTypeStartStreaming     = "start_streaming"
	ActionTypeStopStreaming      = "stop_streaming"
	ActionTypeToggleVirtualCam   = "toggle_virtual_cam"
	ActionTypeToggleReplayBuffer = "toggle_replay_buffer"
	ActionTypeSaveReplay         = "save_replay"
	ActionTypeTriggerHotkey      = "trigger_hotkey"
	ActionTypeTriggerTransition  = "trigger_transition"
	ActionTypeSetPreviewScene    = "set_preview_scene"
	ActionTypeOBSRaw             = "obs_raw" // Execute any obs-websocket v5.7+ request
	ActionTypeDelay              = "delay"
)

// Rule mirrors storage.AutomationRule with helper accessors.
type Rule = storage.AutomationRule

// Action mirrors storage.RuleAction.
type Action = storage.RuleAction

// ActionResult mirrors storage.ActionResult.
type ActionResult = storage.ActionResult

// ExecutionResult captures the outcome of a single rule execution.
type ExecutionResult struct {
	ExecutionID   int64          `json:"execution_id"`
	RuleID        int64          `json:"rule_id"`
	RuleName      string         `json:"rule_name"`
	Instance      string         `json:"instance"`
	TriggerType   string         `json:"trigger_type"`
	TriggerData   map[string]any `json:"trigger_data,omitempty"`
	StartedAt     time.Time      `json:"started_at"`
	CompletedAt   time.Time      `json:"completed_at"`
	Status        string         `json:"status"`
	ActionResults []ActionResult `json:"action_results,omitempty"`
	Error         string         `json:"error,omitempty"`
	DurationMs    int64          `json:"duration_ms"`
}

// ProgressFunc receives step-by-step execution updates (used by MCP Tasks).
type ProgressFunc func(stepIndex, totalSteps int, actionType string)

// SupportedEventTypes lists all OBS EventBus event types eligible as triggers.
func SupportedEventTypes() []string {
	return []string{
		string(obs.EventSceneChanged),
		string(obs.EventSceneCreated),
		string(obs.EventSceneRemoved),
		string(obs.EventPreviewSceneChanged),
		string(obs.EventRecordingStarted),
		string(obs.EventRecordingStopped),
		string(obs.EventRecordingPaused),
		string(obs.EventRecordingResumed),
		string(obs.EventRecordingFileChanged),
		string(obs.EventStreamingStarted),
		string(obs.EventStreamingStopped),
		string(obs.EventVirtualCamStarted),
		string(obs.EventVirtualCamStopped),
		string(obs.EventReplayBufferSaved),
		string(obs.EventInputMuteChanged),
		string(obs.EventInputVolumeChanged),
		string(obs.EventSourceVisibilityChanged),
		string(obs.EventTransitionStarted),
		string(obs.EventStudioModeChanged),
		string(obs.EventCanvasCreated),
		string(obs.EventCanvasRemoved),
		string(obs.EventCanvasNameChanged),
	}
}

// SupportedActionTypes lists all automation action types.
func SupportedActionTypes() []string {
	return []string{
		ActionTypeSetScene,
		ActionTypeToggleMute,
		ActionTypeSetMute,
		ActionTypeSetVolume,
		ActionTypeToggleVisibility,
		ActionTypeSetVisibility,
		ActionTypeStartRecording,
		ActionTypeStopRecording,
		ActionTypePauseRecording,
		ActionTypeResumeRecording,
		ActionTypeSplitRecording,
		ActionTypeStartStreaming,
		ActionTypeStopStreaming,
		ActionTypeToggleVirtualCam,
		ActionTypeToggleReplayBuffer,
		ActionTypeSaveReplay,
		ActionTypeTriggerHotkey,
		ActionTypeTriggerTransition,
		ActionTypeSetPreviewScene,
		ActionTypeOBSRaw,
		ActionTypeDelay,
	}
}

func ruleEventType(r *Rule) string {
	if r.TriggerType != TriggerTypeEvent || r.TriggerConfig == nil {
		return ""
	}
	v, _ := r.TriggerConfig["event_type"].(string)
	return v
}

func ruleEventFilter(r *Rule) map[string]any {
	if r.TriggerConfig == nil {
		return nil
	}
	m, _ := r.TriggerConfig["event_filter"].(map[string]any)
	return m
}

func ruleSchedule(r *Rule) string {
	if r.TriggerType != TriggerTypeSchedule || r.TriggerConfig == nil {
		return ""
	}
	v, _ := r.TriggerConfig["schedule"].(string)
	return v
}

func actionOnError(a Action) string {
	if a.OnError == ActionErrorStop {
		return ActionErrorStop
	}
	return ActionErrorContinue
}
