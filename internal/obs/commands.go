package obs

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/andreykaipov/goobs/api/requests/canvases"
	"github.com/andreykaipov/goobs/api/requests/general"
	"github.com/andreykaipov/goobs/api/requests/inputs"
	"github.com/andreykaipov/goobs/api/requests/sceneitems"
	"github.com/andreykaipov/goobs/api/requests/scenes"
	"github.com/andreykaipov/goobs/api/requests/sources"
	"github.com/andreykaipov/goobs/api/requests/transitions"
	"github.com/andreykaipov/goobs/api/requests/ui"
)

// GetOBSStatus collects a comprehensive broadcast status snapshot for this OBS instance.
func (c *Client) GetOBSStatus(ctx context.Context) (*OBSStatus, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	status := &OBSStatus{
		Instance: c.opts.Instance,
		State:    c.State(),
	}
	conn, err := c.connectedClient()
	if err != nil {
		return status, nil
	}
	status.Connected = true

	if v, err := conn.General.GetVersion(); err == nil && v != nil {
		status.Version = v.ObsVersion
		status.WebSocketVersion = v.ObsWebSocketVersion
		status.Platform = v.Platform
	}
	if st, err := conn.General.GetStats(); err == nil && st != nil {
		status.FPS = st.ActiveFps
		status.FrameTimeMs = st.AverageFrameRenderTime
		status.CPUUsage = st.CpuUsage
		status.MemoryMB = st.MemoryUsage
		status.RenderSkipped = int(st.RenderSkippedFrames)
		status.OutputSkipped = int(st.OutputSkippedFrames)
	}
	if sl, err := conn.Scenes.GetSceneList(); err == nil && sl != nil {
		status.CurrentScene = sl.CurrentProgramSceneName
		status.PreviewScene = sl.CurrentPreviewSceneName
	}
	if sm, err := conn.Ui.GetStudioModeEnabled(); err == nil && sm != nil {
		status.StudioMode = sm.StudioModeEnabled
	}
	if rs, err := conn.Record.GetRecordStatus(); err == nil && rs != nil {
		status.Recording = rs.OutputActive
		status.RecordingPaused = rs.OutputPaused
		status.RecordingTime = rs.OutputTimecode
	}
	if ss, err := conn.Stream.GetStreamStatus(); err == nil && ss != nil {
		status.Streaming = ss.OutputActive
		status.StreamingTime = ss.OutputTimecode
	}
	if vc, err := conn.Outputs.GetVirtualCamStatus(); err == nil && vc != nil {
		status.VirtualCam = vc.OutputActive
	}
	if rb, err := conn.Outputs.GetReplayBufferStatus(); err == nil && rb != nil {
		status.ReplayBuffer = rb.OutputActive
	}
	return status, nil
}

// GetSceneList lists scene names plus active program and preview scenes (optionally scoped to a canvas).
func (c *Client) GetSceneList(ctx context.Context, canvasUUID string) ([]string, string, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", "", err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, "", "", err
	}
	params := scenes.NewGetSceneListParams()
	if canvasUUID != "" {
		params.WithCanvasUuid(canvasUUID)
	}
	resp, err := conn.Scenes.GetSceneList(params)
	if err != nil {
		return nil, "", "", fmt.Errorf("GetSceneList: %w", err)
	}
	names := make([]string, len(resp.Scenes))
	for i, s := range resp.Scenes {
		names[i] = s.SceneName
	}
	return names, resp.CurrentProgramSceneName, resp.CurrentPreviewSceneName, nil
}

// GetScene returns detailed scene items and transforms for a scene.
func (c *Client) GetScene(ctx context.Context, name string) (*Scene, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, err
	}
	resp, err := conn.SceneItems.GetSceneItemList(&sceneitems.GetSceneItemListParams{
		SceneName: &name,
	})
	if err != nil {
		return nil, fmt.Errorf("GetSceneItemList(%q): %w", name, err)
	}
	out := &Scene{
		Name:    name,
		Sources: make([]SceneSource, 0, len(resp.SceneItems)),
	}
	for _, item := range resp.SceneItems {
		tr := item.SceneItemTransform
		out.Sources = append(out.Sources, SceneSource{
			ID:       int(item.SceneItemID),
			Name:     item.SourceName,
			Type:     item.SourceType,
			Enabled:  item.SceneItemEnabled,
			Locked:   item.SceneItemLocked,
			X:        tr.PositionX,
			Y:        tr.PositionY,
			Width:    tr.Width,
			Height:   tr.Height,
			ScaleX:   tr.ScaleX,
			ScaleY:   tr.ScaleY,
			Rotation: tr.Rotation,
		})
	}
	return out, nil
}

func (c *Client) SetCurrentScene(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Scenes.SetCurrentProgramScene(&scenes.SetCurrentProgramSceneParams{SceneName: &name})
	return err
}

func (c *Client) CreateScene(ctx context.Context, name, canvasUUID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	params := &scenes.CreateSceneParams{SceneName: &name}
	if canvasUUID != "" {
		params.CanvasUuid = &canvasUUID
	}
	_, err = conn.Scenes.CreateScene(params)
	return err
}

func (c *Client) RemoveScene(ctx context.Context, name, canvasUUID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	params := &scenes.RemoveSceneParams{SceneName: &name}
	if canvasUUID != "" {
		params.CanvasUuid = &canvasUUID
	}
	_, err = conn.Scenes.RemoveScene(params)
	return err
}

func (c *Client) GetStudioMode(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return false, err
	}
	resp, err := conn.Ui.GetStudioModeEnabled()
	if err != nil {
		return false, err
	}
	return resp.StudioModeEnabled, nil
}

func (c *Client) SetStudioMode(ctx context.Context, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Ui.SetStudioModeEnabled(&ui.SetStudioModeEnabledParams{StudioModeEnabled: &enabled})
	return err
}

func (c *Client) GetPreviewScene(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return "", err
	}
	resp, err := conn.Scenes.GetCurrentPreviewScene()
	if err != nil {
		return "", err
	}
	return resp.SceneName, nil
}

func (c *Client) SetPreviewScene(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Scenes.SetCurrentPreviewScene(&scenes.SetCurrentPreviewSceneParams{SceneName: &name})
	return err
}

func (c *Client) TriggerTransition(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Transitions.TriggerStudioModeTransition()
	return err
}

func (c *Client) ListTransitions(ctx context.Context) ([]TransitionInfo, string, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", 0, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, "", 0, err
	}
	listResp, err := conn.Transitions.GetSceneTransitionList()
	if err != nil {
		return nil, "", 0, err
	}
	curResp, _ := conn.Transitions.GetCurrentSceneTransition()
	duration := 0
	if curResp != nil {
		duration = int(curResp.TransitionDuration)
	}
	out := make([]TransitionInfo, 0, len(listResp.Transitions))
	for _, tr := range listResp.Transitions {
		out = append(out, TransitionInfo{
			Name:         tr.TransitionName,
			Kind:         tr.TransitionKind,
			Configurable: tr.TransitionConfigurable,
			Fixed:        tr.TransitionFixed,
		})
	}
	return out, listResp.CurrentSceneTransitionName, duration, nil
}

func (c *Client) SetCurrentTransition(ctx context.Context, name string, durationMs *int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	if name != "" {
		if _, err := conn.Transitions.SetCurrentSceneTransition(&transitions.SetCurrentSceneTransitionParams{
			TransitionName: &name,
		}); err != nil {
			return err
		}
	}
	if durationMs != nil {
		d := float64(*durationMs)
		if _, err := conn.Transitions.SetCurrentSceneTransitionDuration(&transitions.SetCurrentSceneTransitionDurationParams{
			TransitionDuration: &d,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) GetRecordingStatus(ctx context.Context) (*RecordingStatus, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, err
	}
	resp, err := conn.Record.GetRecordStatus()
	if err != nil {
		return nil, err
	}
	return &RecordingStatus{
		Active:      resp.OutputActive,
		Paused:      resp.OutputPaused,
		Timecode:    resp.OutputTimecode,
		OutputBytes: int64(resp.OutputBytes),
	}, nil
}

func (c *Client) StartRecording(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Record.StartRecord()
	return err
}

func (c *Client) StopRecording(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return "", err
	}
	resp, err := conn.Record.StopRecord()
	if err != nil {
		return "", err
	}
	return resp.OutputPath, nil
}

func (c *Client) PauseRecording(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Record.PauseRecord()
	return err
}

func (c *Client) ResumeRecording(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Record.ResumeRecord()
	return err
}

func (c *Client) SplitRecordFile(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Record.SplitRecordFile()
	return err
}

func (c *Client) GetStreamingStatus(ctx context.Context) (*StreamingStatus, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, err
	}
	resp, err := conn.Stream.GetStreamStatus()
	if err != nil {
		return nil, err
	}
	return &StreamingStatus{
		Active:       resp.OutputActive,
		Reconnecting: resp.OutputReconnecting,
		Timecode:     resp.OutputTimecode,
		TotalBytes:   int64(resp.OutputBytes),
		TotalFrames:  int(resp.OutputTotalFrames),
		Skipped:      int(resp.OutputSkippedFrames),
	}, nil
}

func (c *Client) StartStreaming(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Stream.StartStream()
	return err
}

func (c *Client) StopStreaming(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Stream.StopStream()
	return err
}

func (c *Client) GetVirtualCamStatus(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return false, err
	}
	resp, err := conn.Outputs.GetVirtualCamStatus()
	if err != nil {
		return false, err
	}
	return resp.OutputActive, nil
}

func (c *Client) ToggleVirtualCam(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return false, err
	}
	resp, err := conn.Outputs.ToggleVirtualCam()
	if err != nil {
		return false, err
	}
	return resp.OutputActive, nil
}

func (c *Client) GetReplayBufferStatus(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return false, err
	}
	resp, err := conn.Outputs.GetReplayBufferStatus()
	if err != nil {
		return false, err
	}
	return resp.OutputActive, nil
}

func (c *Client) ToggleReplayBuffer(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return false, err
	}
	resp, err := conn.Outputs.ToggleReplayBuffer()
	if err != nil {
		return false, err
	}
	return resp.OutputActive, nil
}

func (c *Client) SaveReplayBuffer(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Outputs.SaveReplayBuffer()
	return err
}

func (c *Client) GetLastReplay(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return "", err
	}
	resp, err := conn.Outputs.GetLastReplayBufferReplay()
	if err != nil {
		return "", err
	}
	return resp.SavedReplayPath, nil
}

func (c *Client) ListHotkeys(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, err
	}
	resp, err := conn.General.GetHotkeyList()
	if err != nil {
		return nil, err
	}
	return resp.Hotkeys, nil
}

func (c *Client) TriggerHotkey(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.General.TriggerHotkeyByName(&general.TriggerHotkeyByNameParams{HotkeyName: &name})
	return err
}

func (c *Client) ListAudioInputs(ctx context.Context) ([]AudioInput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, err
	}
	resp, err := conn.Inputs.GetInputList()
	if err != nil {
		return nil, err
	}
	out := make([]AudioInput, 0)
	for _, in := range resp.Inputs {
		vol, err := conn.Inputs.GetInputVolume(&inputs.GetInputVolumeParams{InputName: &in.InputName})
		if err != nil {
			continue // Non-audio input
		}
		muted := false
		if m, err := conn.Inputs.GetInputMute(&inputs.GetInputMuteParams{InputName: &in.InputName}); err == nil && m != nil {
			muted = m.InputMuted
		}
		monitor := ""
		if mt, err := conn.Inputs.GetInputAudioMonitorType(&inputs.GetInputAudioMonitorTypeParams{InputName: &in.InputName}); err == nil && mt != nil {
			monitor = mt.MonitorType
		}
		out = append(out, AudioInput{
			Name:          in.InputName,
			InputKind:     in.InputKind,
			VolumeMul:     vol.InputVolumeMul,
			VolumeDB:      vol.InputVolumeDb,
			VolumePercent: DBToSliderPercent(vol.InputVolumeMul, vol.InputVolumeDb),
			Muted:         muted,
			MonitorType:   monitor,
		})
	}
	return out, nil
}

func (c *Client) GetInputMute(ctx context.Context, name string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return false, err
	}
	resp, err := conn.Inputs.GetInputMute(&inputs.GetInputMuteParams{InputName: &name})
	if err != nil {
		return false, err
	}
	return resp.InputMuted, nil
}

func (c *Client) SetInputMute(ctx context.Context, name string, muted bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Inputs.SetInputMute(&inputs.SetInputMuteParams{InputName: &name, InputMuted: &muted})
	return err
}

func (c *Client) ToggleInputMute(ctx context.Context, name string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return false, err
	}
	resp, err := conn.Inputs.ToggleInputMute(&inputs.ToggleInputMuteParams{InputName: &name})
	if err != nil {
		return false, err
	}
	return resp.InputMuted, nil
}

func (c *Client) GetInputVolume(ctx context.Context, name string) (float64, float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return 0, 0, err
	}
	resp, err := conn.Inputs.GetInputVolume(&inputs.GetInputVolumeParams{InputName: &name})
	if err != nil {
		return 0, 0, err
	}
	return resp.InputVolumeMul, resp.InputVolumeDb, nil
}

func (c *Client) SetInputVolume(ctx context.Context, name string, db *float64, mul *float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.Inputs.SetInputVolume(&inputs.SetInputVolumeParams{
		InputName:      &name,
		InputVolumeDb:  db,
		InputVolumeMul: mul,
	})
	return err
}

func (c *Client) ToggleSourceVisibility(ctx context.Context, sceneName string, sceneItemID int) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return false, err
	}
	cur, err := conn.SceneItems.GetSceneItemEnabled(&sceneitems.GetSceneItemEnabledParams{
		SceneName:   &sceneName,
		SceneItemId: &sceneItemID,
	})
	if err != nil {
		return false, err
	}
	next := !cur.SceneItemEnabled
	if err := c.SetSourceVisibility(ctx, sceneName, sceneItemID, next); err != nil {
		return false, err
	}
	return next, nil
}

func (c *Client) SetSourceVisibility(ctx context.Context, sceneName string, sceneItemID int, visible bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return err
	}
	_, err = conn.SceneItems.SetSceneItemEnabled(&sceneitems.SetSceneItemEnabledParams{
		SceneName:        &sceneName,
		SceneItemId:      &sceneItemID,
		SceneItemEnabled: &visible,
	})
	return err
}

func (c *Client) CaptureSceneState(ctx context.Context, sceneName string) ([]SourceState, error) {
	sc, err := c.GetScene(ctx, sceneName)
	if err != nil {
		return nil, err
	}
	states := make([]SourceState, 0, len(sc.Sources))
	for _, src := range sc.Sources {
		states = append(states, SourceState{
			Name:    src.Name,
			Visible: src.Enabled,
		})
	}
	return states, nil
}

func (c *Client) ApplyScenePreset(ctx context.Context, sceneName string, states []SourceState) error {
	sc, err := c.GetScene(ctx, sceneName)
	if err != nil {
		return err
	}
	idByName := make(map[string]int, len(sc.Sources))
	for _, src := range sc.Sources {
		idByName[src.Name] = src.ID
	}
	for _, st := range states {
		id, ok := idByName[st.Name]
		if !ok {
			continue
		}
		if err := c.SetSourceVisibility(ctx, sceneName, id, st.Visible); err != nil {
			return fmt.Errorf("apply visibility for %q: %w", st.Name, err)
		}
	}
	return nil
}

// TakeScreenshot captures an OBS source/scene and returns decoded raw image bytes and MIME type.
func (c *Client) TakeScreenshot(ctx context.Context, opts ScreenshotOptions) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, "", err
	}
	format := strings.ToLower(opts.Format)
	if format == "" {
		format = "png"
	}
	if format == "jpeg" {
		format = "jpg"
	}
	params := &sources.GetSourceScreenshotParams{
		SourceName:  &opts.SourceName,
		ImageFormat: &format,
	}
	if opts.Width > 0 {
		w := float64(opts.Width)
		params.ImageWidth = &w
	}
	if opts.Height > 0 {
		h := float64(opts.Height)
		params.ImageHeight = &h
	}
	if opts.Quality > 0 {
		q := float64(opts.Quality)
		params.ImageCompressionQuality = &q
	}
	resp, err := conn.Sources.GetSourceScreenshot(params)
	if err != nil {
		return nil, "", fmt.Errorf("GetSourceScreenshot(%q): %w", opts.SourceName, err)
	}
	dataURI := resp.ImageData
	mimeType := "image/png"
	if format == "jpg" {
		mimeType = "image/jpeg"
	} else if format == "webp" {
		mimeType = "image/webp"
	}
	b64 := dataURI
	if header, payload, ok := strings.Cut(dataURI, ","); ok {
		b64 = payload
		if strings.Contains(header, "image/jpeg") {
			mimeType = "image/jpeg"
		} else if strings.Contains(header, "image/webp") {
			mimeType = "image/webp"
		} else if strings.Contains(header, "image/png") {
			mimeType = "image/png"
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, "", fmt.Errorf("decode screenshot bytes: %w", err)
	}
	return decoded, mimeType, nil
}

// GetCanvasList returns all OBS 30–33 canvases.
func (c *Client) GetCanvasList(ctx context.Context) ([]CanvasInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.connectedClient()
	if err != nil {
		return nil, err
	}
	resp, err := conn.Canvases.GetCanvasList(&canvases.GetCanvasListParams{})
	if err != nil {
		return nil, fmt.Errorf("GetCanvasList: %w", err)
	}
	out := make([]CanvasInfo, 0, len(resp.Canvases))
	for _, raw := range resp.Canvases {
		name, _ := raw["canvasName"].(string)
		uuid, _ := raw["canvasUuid"].(string)
		out = append(out, CanvasInfo{
			Name: name,
			UUID: uuid,
			Raw:  raw,
		})
	}
	return out, nil
}
