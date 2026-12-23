// Package obs provides multi-instance OBS Studio WebSocket v5.7+ supervision,
// typed domain operations, a pub/sub event bus, and a reflection-indexed raw/batch dispatcher.
package obs

import (
	"context"
	"math"
)

// ConnectionState describes the lifecycle state of an OBS WebSocket supervisor.
type ConnectionState string

const (
	StateDisconnected ConnectionState = "disconnected"
	StateConnecting   ConnectionState = "connecting"
	StateConnected    ConnectionState = "connected"
	StateReconnecting ConnectionState = "reconnecting"
)

// ConnectionStatus reports runtime connectivity and OBS server metadata for one instance.
type ConnectionStatus struct {
	Instance         string          `json:"instance"`
	State            ConnectionState `json:"state"`
	Connected        bool            `json:"connected"`
	Host             string          `json:"host"`
	Port             int             `json:"port"`
	OBSVersion       string          `json:"obs_version,omitempty"`
	WebSocketVersion string          `json:"websocket_version,omitempty"`
	Platform         string          `json:"platform,omitempty"`
	LastError        string          `json:"last_error,omitempty"`
}

// OBSStatus aggregates high-level broadcast telemetry for an instance.
type OBSStatus struct {
	Instance         string          `json:"instance"`
	State            ConnectionState `json:"state"`
	Connected        bool            `json:"connected"`
	Version          string          `json:"obs_version,omitempty"`
	WebSocketVersion string          `json:"websocket_version,omitempty"`
	Platform         string          `json:"platform,omitempty"`
	CurrentScene     string          `json:"current_scene,omitempty"`
	PreviewScene     string          `json:"preview_scene,omitempty"`
	StudioMode       bool            `json:"studio_mode"`
	Recording        bool            `json:"recording"`
	RecordingPaused  bool            `json:"recording_paused"`
	RecordingTime    string          `json:"recording_timecode,omitempty"`
	Streaming        bool            `json:"streaming"`
	StreamingTime    string          `json:"streaming_timecode,omitempty"`
	VirtualCam       bool            `json:"virtual_cam"`
	ReplayBuffer     bool            `json:"replay_buffer"`
	FPS              float64         `json:"fps"`
	FrameTimeMs      float64         `json:"frame_time_ms"`
	CPUUsage         float64         `json:"cpu_usage"`
	MemoryMB         float64         `json:"memory_mb"`
	RenderSkipped    int             `json:"render_skipped_frames"`
	OutputSkipped    int             `json:"output_skipped_frames"`
}

// Scene represents an OBS scene and its items.
type Scene struct {
	Name    string        `json:"name"`
	UUID    string        `json:"uuid,omitempty"`
	Index   int           `json:"index"`
	Sources []SceneSource `json:"sources"`
}

// SceneSource represents one scene item with transform metadata.
type SceneSource struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Enabled  bool    `json:"enabled"`
	Locked   bool    `json:"locked"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	ScaleX   float64 `json:"scale_x"`
	ScaleY   float64 `json:"scale_y"`
	Rotation float64 `json:"rotation"`
}

// AudioInput describes an audio-capable OBS input.
type AudioInput struct {
	Name          string  `json:"name"`
	InputKind     string  `json:"input_kind"`
	VolumeMul     float64 `json:"volume_mul"`
	VolumeDB      float64 `json:"volume_db"`
	VolumePercent float64 `json:"volume_percent"`
	Muted         bool    `json:"muted"`
	MonitorType   string  `json:"monitor_type,omitempty"`
}

// RecordingStatus holds recording output telemetry.
type RecordingStatus struct {
	Active      bool   `json:"active"`
	Paused      bool   `json:"paused"`
	Timecode    string `json:"timecode,omitempty"`
	OutputBytes int64  `json:"output_bytes"`
}

// StreamingStatus holds streaming output telemetry.
type StreamingStatus struct {
	Active       bool   `json:"active"`
	Reconnecting bool   `json:"reconnecting"`
	Timecode     string `json:"timecode,omitempty"`
	TotalBytes   int64  `json:"total_bytes"`
	TotalFrames  int    `json:"total_frames"`
	Skipped      int    `json:"skipped_frames"`
}

// TransitionInfo describes an available scene transition.
type TransitionInfo struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Configurable bool   `json:"configurable"`
	Fixed        bool   `json:"fixed"`
}

// CanvasInfo describes an OBS 30–33 canvas.
type CanvasInfo struct {
	Name string         `json:"name"`
	UUID string         `json:"uuid"`
	Raw  map[string]any `json:"raw,omitempty"`
}

// SourceState captures visibility state used by scene presets.
type SourceState struct {
	Name     string         `json:"name"`
	Visible  bool           `json:"visible"`
	Settings map[string]any `json:"settings,omitempty"`
}

// ScreenshotOptions configures an OBS source/scene screenshot request.
type ScreenshotOptions struct {
	SourceName string
	Format     string // png, jpg, webp
	Width      int
	Height     int
	Quality    int
}

// BatchRequest represents one request inside CallBatch.
type BatchRequest struct {
	RequestType string         `json:"requestType"`
	RequestData map[string]any `json:"requestData,omitempty"`
}

// BatchResult holds one per-step outcome from CallBatch.
type BatchResult struct {
	Index       int            `json:"index"`
	RequestType string         `json:"requestType"`
	Success     bool           `json:"success"`
	Response    map[string]any `json:"response,omitempty"`
	Error       string         `json:"error,omitempty"`
}

// Controller is the context-aware interface implemented by a single OBS instance client (and test fakes).
type Controller interface {
	InstanceName() string
	Start(ctx context.Context) error
	Stop() error
	State() ConnectionState
	IsConnected() bool
	ConnectionStatus(ctx context.Context) ConnectionStatus

	// Status & telemetry
	GetOBSStatus(ctx context.Context) (*OBSStatus, error)

	// Scenes & studio mode
	GetSceneList(ctx context.Context, canvasUUID string) (scenes []string, currentProgram string, currentPreview string, err error)
	GetScene(ctx context.Context, name string) (*Scene, error)
	SetCurrentScene(ctx context.Context, name string) error
	CreateScene(ctx context.Context, name, canvasUUID string) error
	RemoveScene(ctx context.Context, name, canvasUUID string) error
	GetStudioMode(ctx context.Context) (bool, error)
	SetStudioMode(ctx context.Context, enabled bool) error
	GetPreviewScene(ctx context.Context) (string, error)
	SetPreviewScene(ctx context.Context, name string) error
	TriggerTransition(ctx context.Context) error
	ListTransitions(ctx context.Context) ([]TransitionInfo, string, int, error)
	SetCurrentTransition(ctx context.Context, name string, durationMs *int) error

	// Recording & Streaming & Outputs
	GetRecordingStatus(ctx context.Context) (*RecordingStatus, error)
	StartRecording(ctx context.Context) error
	StopRecording(ctx context.Context) (string, error)
	PauseRecording(ctx context.Context) error
	ResumeRecording(ctx context.Context) error
	SplitRecordFile(ctx context.Context) error
	GetStreamingStatus(ctx context.Context) (*StreamingStatus, error)
	StartStreaming(ctx context.Context) error
	StopStreaming(ctx context.Context) error
	GetVirtualCamStatus(ctx context.Context) (bool, error)
	ToggleVirtualCam(ctx context.Context) (bool, error)
	GetReplayBufferStatus(ctx context.Context) (bool, error)
	ToggleReplayBuffer(ctx context.Context) (bool, error)
	SaveReplayBuffer(ctx context.Context) error
	GetLastReplay(ctx context.Context) (string, error)
	ListHotkeys(ctx context.Context) ([]string, error)
	TriggerHotkey(ctx context.Context, name string) error

	// Audio
	ListAudioInputs(ctx context.Context) ([]AudioInput, error)
	GetInputMute(ctx context.Context, name string) (bool, error)
	SetInputMute(ctx context.Context, name string, muted bool) error
	ToggleInputMute(ctx context.Context, name string) (bool, error)
	GetInputVolume(ctx context.Context, name string) (mul float64, db float64, err error)
	SetInputVolume(ctx context.Context, name string, db *float64, mul *float64) error

	// Sources, Presets, Screenshots, Canvases
	ToggleSourceVisibility(ctx context.Context, sceneName string, sceneItemID int) (bool, error)
	SetSourceVisibility(ctx context.Context, sceneName string, sceneItemID int, visible bool) error
	CaptureSceneState(ctx context.Context, sceneName string) ([]SourceState, error)
	ApplyScenePreset(ctx context.Context, sceneName string, states []SourceState) error
	TakeScreenshot(ctx context.Context, opts ScreenshotOptions) (data []byte, mimeType string, err error)
	GetCanvasList(ctx context.Context) ([]CanvasInfo, error)

	// Universal obs-websocket v5.7+ escape hatch (powers Code Mode)
	CallRaw(ctx context.Context, requestType string, params map[string]any) (map[string]any, error)
	CallBatch(ctx context.Context, reqs []BatchRequest, haltOnFailure bool) ([]BatchResult, error)
}

// DBToSliderPercent maps decibels (-inf..0 dB) to a 0–100 perceptual loudness slider
// using Stevens' power law (slider = 10^(dB/30) * 100).
func DBToSliderPercent(volumeMul, volumeDB float64) float64 {
	if volumeMul <= 0 || volumeDB <= -60 || math.IsInf(volumeDB, -1) || math.IsNaN(volumeDB) {
		return 0
	}
	pct := math.Pow(10, volumeDB/30.0) * 100.0
	if pct > 100 {
		return 100
	}
	if pct < 0 {
		return 0
	}
	return math.Round(pct*10) / 10
}

// SliderPercentToDB converts a 0–100 logarithmic fader slider back into dB (-100..0).
func SliderPercentToDB(percent float64) float64 {
	if percent <= 0 {
		return -100
	}
	if percent >= 100 {
		return 0
	}
	db := 30.0 * math.Log10(percent/100.0)
	return math.Round(db*2) / 2 // 0.5 dB snaps
}
