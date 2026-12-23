package obs

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

// FakeController is a clean, thread-safe in-memory OBS simulator implementing Controller.
// Used across unit and integration tests for obs, automation, screenshot, codemode, mcp, web, and tui.
type FakeController struct {
	mu           sync.RWMutex
	instance     string
	connected    bool
	currentScene string
	previewScene string
	studioMode   bool
	recording    bool
	recPaused    bool
	streaming    bool
	virtualCam   bool
	replayBuffer bool
	lastReplay   string
	scenes       map[string]*Scene
	audio        map[string]*AudioInput
	transitions  []TransitionInfo
	curTrans     string
	transDur     int
	hotkeys      []string
	canvases     []CanvasInfo
	rawCalls     []BatchRequest
	rawHandler   func(requestType string, params map[string]any) (map[string]any, error)
	bus          *EventBus
}

var _ Controller = (*FakeController)(nil)

// NewFakeController returns a populated in-memory OBS simulator.
func NewFakeController(instance string, bus *EventBus) *FakeController {
	if instance == "" {
		instance = "default"
	}
	if bus == nil {
		bus = NewEventBus()
	}
	return &FakeController{
		instance:     instance,
		connected:    true,
		currentScene: "Gaming",
		previewScene: "Starting Soon",
		curTrans:     "Fade",
		transDur:     300,
		lastReplay:   "/recordings/replay-01.mp4",
		bus:          bus,
		scenes: map[string]*Scene{
			"Gaming": {
				Name: "Gaming", Index: 0,
				Sources: []SceneSource{
					{ID: 1, Name: "Game Capture", Type: "OBS_SOURCE_TYPE_INPUT", Enabled: true, Width: 1920, Height: 1080},
					{ID: 2, Name: "Webcam", Type: "OBS_SOURCE_TYPE_INPUT", Enabled: true, X: 1480, Y: 780, Width: 400, Height: 260},
				},
			},
			"Starting Soon": {
				Name: "Starting Soon", Index: 1,
				Sources: []SceneSource{
					{ID: 3, Name: "Intro Banner", Type: "OBS_SOURCE_TYPE_INPUT", Enabled: true, Width: 1920, Height: 1080},
				},
			},
			"BRB": {
				Name: "BRB", Index: 2,
				Sources: []SceneSource{
					{ID: 4, Name: "BRB Card", Type: "OBS_SOURCE_TYPE_INPUT", Enabled: true, Width: 1920, Height: 1080},
				},
			},
		},
		audio: map[string]*AudioInput{
			"Mic/Aux":       {Name: "Mic/Aux", InputKind: "wasapi_input_capture", VolumeMul: 1.0, VolumeDB: 0, VolumePercent: 100, Muted: false},
			"Desktop Audio": {Name: "Desktop Audio", InputKind: "wasapi_output_capture", VolumeMul: 0.5, VolumeDB: -6.0, VolumePercent: DBToSliderPercent(0.5, -6.0), Muted: false},
		},
		transitions: []TransitionInfo{
			{Name: "Cut", Kind: "cut_transition", Fixed: true},
			{Name: "Fade", Kind: "fade_transition", Configurable: true},
			{Name: "Slide", Kind: "slide_transition", Configurable: true},
		},
		hotkeys: []string{"OBSBasic.StartRecording", "OBSBasic.StartStreaming", "ReplayBuffer.Save"},
		canvases: []CanvasInfo{
			{Name: "Main", UUID: "canvas-main-uuid"},
			{Name: "Vertical", UUID: "canvas-vertical-uuid"},
		},
	}
}

func (f *FakeController) SetConnected(v bool) {
	f.mu.Lock()
	f.connected = v
	f.mu.Unlock()
}

func (f *FakeController) SetRawHandler(fn func(requestType string, params map[string]any) (map[string]any, error)) {
	f.mu.Lock()
	f.rawHandler = fn
	f.mu.Unlock()
}

func (f *FakeController) RawCalls() []BatchRequest {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return slices.Clone(f.rawCalls)
}

func (f *FakeController) InstanceName() string            { return f.instance }
func (f *FakeController) Start(ctx context.Context) error { return nil }
func (f *FakeController) Stop() error                     { return nil }
func (f *FakeController) IsConnected() bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.connected
}
func (f *FakeController) State() ConnectionState {
	if f.IsConnected() {
		return StateConnected
	}
	return StateDisconnected
}
func (f *FakeController) ConnectionStatus(_ context.Context) ConnectionStatus {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return ConnectionStatus{
		Instance:         f.instance,
		State:            f.State(),
		Connected:        f.connected,
		Host:             "127.0.0.1",
		Port:             4455,
		OBSVersion:       "31.0.0",
		WebSocketVersion: "5.7.0",
		Platform:         "windows",
	}
}

func (f *FakeController) GetOBSStatus(_ context.Context) (*OBSStatus, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return &OBSStatus{
		Instance:         f.instance,
		State:            f.State(),
		Connected:        f.connected,
		Version:          "31.0.0",
		WebSocketVersion: "5.7.0",
		Platform:         "windows",
		CurrentScene:     f.currentScene,
		PreviewScene:     f.previewScene,
		StudioMode:       f.studioMode,
		Recording:        f.recording,
		RecordingPaused:  f.recPaused,
		Streaming:        f.streaming,
		VirtualCam:       f.virtualCam,
		ReplayBuffer:     f.replayBuffer,
		FPS:              60.0,
		FrameTimeMs:      2.4,
		CPUUsage:         4.2,
		MemoryMB:         312.5,
	}, nil
}

func (f *FakeController) GetSceneList(_ context.Context, _ string) ([]string, string, string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if !f.connected {
		return nil, "", "", fmt.Errorf("not connected")
	}
	names := make([]string, 0, len(f.scenes))
	for n := range f.scenes {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, f.currentScene, f.previewScene, nil
}

func (f *FakeController) GetScene(_ context.Context, name string) (*Scene, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	s, ok := f.scenes[name]
	if !ok {
		return nil, fmt.Errorf("scene %q not found", name)
	}
	cp := *s
	cp.Sources = slices.Clone(s.Sources)
	return &cp, nil
}

func (f *FakeController) SetCurrentScene(_ context.Context, name string) error {
	f.mu.Lock()
	if _, ok := f.scenes[name]; !ok {
		f.mu.Unlock()
		return fmt.Errorf("scene %q not found", name)
	}
	f.currentScene = name
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventSceneChanged, Data: map[string]any{"scene_name": name}})
	return nil
}

func (f *FakeController) CreateScene(_ context.Context, name, _ string) error {
	f.mu.Lock()
	if _, exists := f.scenes[name]; exists {
		f.mu.Unlock()
		return fmt.Errorf("scene %q already exists", name)
	}
	f.scenes[name] = &Scene{Name: name, Index: len(f.scenes)}
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventSceneCreated, Data: map[string]any{"scene_name": name}})
	return nil
}

func (f *FakeController) RemoveScene(_ context.Context, name, _ string) error {
	f.mu.Lock()
	if _, exists := f.scenes[name]; !exists {
		f.mu.Unlock()
		return fmt.Errorf("scene %q not found", name)
	}
	delete(f.scenes, name)
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventSceneRemoved, Data: map[string]any{"scene_name": name}})
	return nil
}

func (f *FakeController) GetStudioMode(_ context.Context) (bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.studioMode, nil
}

func (f *FakeController) SetStudioMode(_ context.Context, enabled bool) error {
	f.mu.Lock()
	f.studioMode = enabled
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventStudioModeChanged, Data: map[string]any{"enabled": enabled}})
	return nil
}

func (f *FakeController) GetPreviewScene(_ context.Context) (string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.previewScene, nil
}

func (f *FakeController) SetPreviewScene(_ context.Context, name string) error {
	f.mu.Lock()
	if _, ok := f.scenes[name]; !ok {
		f.mu.Unlock()
		return fmt.Errorf("scene %q not found", name)
	}
	f.previewScene = name
	f.mu.Unlock()
	return nil
}

func (f *FakeController) TriggerTransition(_ context.Context) error {
	f.mu.Lock()
	if f.previewScene != "" {
		f.currentScene = f.previewScene
	}
	cur := f.currentScene
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventSceneChanged, Data: map[string]any{"scene_name": cur}})
	return nil
}

func (f *FakeController) ListTransitions(_ context.Context) ([]TransitionInfo, string, int, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return slices.Clone(f.transitions), f.curTrans, f.transDur, nil
}

func (f *FakeController) SetCurrentTransition(_ context.Context, name string, durationMs *int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name != "" {
		f.curTrans = name
	}
	if durationMs != nil {
		f.transDur = *durationMs
	}
	return nil
}

func (f *FakeController) GetRecordingStatus(_ context.Context) (*RecordingStatus, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return &RecordingStatus{Active: f.recording, Paused: f.recPaused, Timecode: "00:01:23.000"}, nil
}

func (f *FakeController) StartRecording(_ context.Context) error {
	f.mu.Lock()
	f.recording = true
	f.recPaused = false
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventRecordingStarted})
	return nil
}

func (f *FakeController) StopRecording(_ context.Context) (string, error) {
	f.mu.Lock()
	f.recording = false
	f.recPaused = false
	f.mu.Unlock()
	path := "/recordings/session.mkv"
	f.bus.Publish(Event{Instance: f.instance, Type: EventRecordingStopped, Data: map[string]any{"output_path": path}})
	return path, nil
}

func (f *FakeController) PauseRecording(_ context.Context) error {
	f.mu.Lock()
	f.recPaused = true
	f.mu.Unlock()
	return nil
}

func (f *FakeController) ResumeRecording(_ context.Context) error {
	f.mu.Lock()
	f.recPaused = false
	f.mu.Unlock()
	return nil
}

func (f *FakeController) SplitRecordFile(_ context.Context) error {
	f.bus.Publish(Event{Instance: f.instance, Type: EventRecordingFileChanged, Data: map[string]any{"new_output_path": "/recordings/session-part2.mkv"}})
	return nil
}

func (f *FakeController) GetStreamingStatus(_ context.Context) (*StreamingStatus, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return &StreamingStatus{Active: f.streaming, Timecode: "00:10:00.000"}, nil
}

func (f *FakeController) StartStreaming(_ context.Context) error {
	f.mu.Lock()
	f.streaming = true
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventStreamingStarted})
	return nil
}

func (f *FakeController) StopStreaming(_ context.Context) error {
	f.mu.Lock()
	f.streaming = false
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventStreamingStopped})
	return nil
}

func (f *FakeController) GetVirtualCamStatus(_ context.Context) (bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.virtualCam, nil
}

func (f *FakeController) ToggleVirtualCam(_ context.Context) (bool, error) {
	f.mu.Lock()
	f.virtualCam = !f.virtualCam
	v := f.virtualCam
	f.mu.Unlock()
	return v, nil
}

func (f *FakeController) GetReplayBufferStatus(_ context.Context) (bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.replayBuffer, nil
}

func (f *FakeController) ToggleReplayBuffer(_ context.Context) (bool, error) {
	f.mu.Lock()
	f.replayBuffer = !f.replayBuffer
	v := f.replayBuffer
	f.mu.Unlock()
	return v, nil
}

func (f *FakeController) SaveReplayBuffer(_ context.Context) error {
	f.bus.Publish(Event{Instance: f.instance, Type: EventReplayBufferSaved, Data: map[string]any{"saved_path": f.lastReplay}})
	return nil
}

func (f *FakeController) GetLastReplay(_ context.Context) (string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.lastReplay, nil
}

func (f *FakeController) ListHotkeys(_ context.Context) ([]string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return slices.Clone(f.hotkeys), nil
}

func (f *FakeController) TriggerHotkey(_ context.Context, name string) error {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if !slices.Contains(f.hotkeys, name) {
		return fmt.Errorf("hotkey %q not found", name)
	}
	return nil
}

func (f *FakeController) ListAudioInputs(_ context.Context) ([]AudioInput, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]AudioInput, 0, len(f.audio))
	for _, a := range f.audio {
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b AudioInput) int {
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	return out, nil
}

func (f *FakeController) GetInputMute(_ context.Context, name string) (bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	a, ok := f.audio[name]
	if !ok {
		return false, fmt.Errorf("input %q not found", name)
	}
	return a.Muted, nil
}

func (f *FakeController) SetInputMute(_ context.Context, name string, muted bool) error {
	f.mu.Lock()
	a, ok := f.audio[name]
	if !ok {
		f.mu.Unlock()
		return fmt.Errorf("input %q not found", name)
	}
	a.Muted = muted
	f.mu.Unlock()
	f.bus.Publish(Event{Instance: f.instance, Type: EventInputMuteChanged, Data: map[string]any{"input_name": name, "muted": muted}})
	return nil
}

func (f *FakeController) ToggleInputMute(ctx context.Context, name string) (bool, error) {
	cur, err := f.GetInputMute(ctx, name)
	if err != nil {
		return false, err
	}
	next := !cur
	return next, f.SetInputMute(ctx, name, next)
}

func (f *FakeController) GetInputVolume(_ context.Context, name string) (float64, float64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	a, ok := f.audio[name]
	if !ok {
		return 0, 0, fmt.Errorf("input %q not found", name)
	}
	return a.VolumeMul, a.VolumeDB, nil
}

func (f *FakeController) SetInputVolume(_ context.Context, name string, db *float64, mul *float64) error {
	f.mu.Lock()
	a, ok := f.audio[name]
	if !ok {
		f.mu.Unlock()
		return fmt.Errorf("input %q not found", name)
	}
	if db != nil {
		a.VolumeDB = *db
		a.VolumePercent = DBToSliderPercent(1.0, *db)
	}
	if mul != nil {
		a.VolumeMul = *mul
	}
	f.mu.Unlock()
	return nil
}

func (f *FakeController) ToggleSourceVisibility(_ context.Context, sceneName string, sceneItemID int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.scenes[sceneName]
	if !ok {
		return false, fmt.Errorf("scene %q not found", sceneName)
	}
	for i := range s.Sources {
		if s.Sources[i].ID == sceneItemID {
			s.Sources[i].Enabled = !s.Sources[i].Enabled
			return s.Sources[i].Enabled, nil
		}
	}
	return false, fmt.Errorf("scene item %d not found", sceneItemID)
}

func (f *FakeController) SetSourceVisibility(_ context.Context, sceneName string, sceneItemID int, visible bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.scenes[sceneName]
	if !ok {
		return fmt.Errorf("scene %q not found", sceneName)
	}
	for i := range s.Sources {
		if s.Sources[i].ID == sceneItemID {
			s.Sources[i].Enabled = visible
			return nil
		}
	}
	return fmt.Errorf("scene item %d not found", sceneItemID)
}

func (f *FakeController) CaptureSceneState(ctx context.Context, sceneName string) ([]SourceState, error) {
	sc, err := f.GetScene(ctx, sceneName)
	if err != nil {
		return nil, err
	}
	out := make([]SourceState, 0, len(sc.Sources))
	for _, s := range sc.Sources {
		out = append(out, SourceState{Name: s.Name, Visible: s.Enabled})
	}
	return out, nil
}

func (f *FakeController) ApplyScenePreset(_ context.Context, sceneName string, states []SourceState) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.scenes[sceneName]
	if !ok {
		return fmt.Errorf("scene %q not found", sceneName)
	}
	vis := make(map[string]bool, len(states))
	for _, st := range states {
		vis[st.Name] = st.Visible
	}
	for i := range s.Sources {
		if v, exists := vis[s.Sources[i].Name]; exists {
			s.Sources[i].Enabled = v
		}
	}
	return nil
}

func (f *FakeController) TakeScreenshot(_ context.Context, opts ScreenshotOptions) ([]byte, string, error) {
	// 1x1 valid PNG pixel
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
	if opts.Format == "jpg" || opts.Format == "jpeg" {
		return pngBytes, "image/jpeg", nil
	}
	return pngBytes, "image/png", nil
}

func (f *FakeController) GetCanvasList(_ context.Context) ([]CanvasInfo, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return slices.Clone(f.canvases), nil
}

func (f *FakeController) CallRaw(_ context.Context, requestType string, params map[string]any) (map[string]any, error) {
	f.mu.Lock()
	f.rawCalls = append(f.rawCalls, BatchRequest{RequestType: requestType, RequestData: params})
	handler := f.rawHandler
	f.mu.Unlock()

	if _, ok := LookupRequest(requestType); !ok {
		return nil, fmt.Errorf("unknown OBS request %q", requestType)
	}
	if handler != nil {
		return handler(requestType, params)
	}
	return map[string]any{"requestType": requestType, "ok": true, "params": params}, nil
}

func (f *FakeController) CallBatch(ctx context.Context, reqs []BatchRequest, haltOnFailure bool) ([]BatchResult, error) {
	out := make([]BatchResult, 0, len(reqs))
	for i, req := range reqs {
		resp, err := f.CallRaw(ctx, req.RequestType, req.RequestData)
		step := BatchResult{Index: i, RequestType: req.RequestType, Success: err == nil, Response: resp}
		if err != nil {
			step.Error = err.Error()
		}
		out = append(out, step)
		if err != nil && haltOnFailure {
			break
		}
	}
	return out, nil
}
