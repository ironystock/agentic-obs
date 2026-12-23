package obs

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/andreykaipov/goobs"
	"github.com/andreykaipov/goobs/api/events"
	"github.com/andreykaipov/goobs/api/events/subscriptions"
)

// ClientOptions configures a supervised single-instance OBS WebSocket client.
type ClientOptions struct {
	Instance        string
	Host            string
	Port            int
	Scheme          string
	Password        string
	ResponseTimeout time.Duration
	WriteTimeout    time.Duration
	HealthInterval  time.Duration
	InitialBackoff  time.Duration
	MaxBackoff      time.Duration
	Bus             *EventBus
	Logger          *slog.Logger
	// DialFunc allows injecting a custom dialer in tests.
	DialFunc func(addr string, opts ...goobs.Option) (*goobs.Client, error)
}

// Client supervises one persistent OBS Studio WebSocket connection with
// single-goroutine exponential backoff reconnect and race-free event streaming.
type Client struct {
	opts   ClientOptions
	logger *slog.Logger
	bus    *EventBus

	mu       sync.RWMutex
	conn     *goobs.Client
	state    ConnectionState
	lastErr  string
	obsVer   string
	wsVer    string
	platform string

	lifecycleMu sync.Mutex
	running     bool
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

// Ensure *Client satisfies Controller at compile time.
var _ Controller = (*Client)(nil)

// NewClient constructs a supervised OBS client (does not dial until Start or ConnectOnce).
func NewClient(opts ClientOptions) *Client {
	if opts.Instance == "" {
		opts.Instance = "default"
	}
	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	if opts.Port <= 0 {
		opts.Port = 4455
	}
	if opts.Scheme == "" {
		opts.Scheme = "ws"
	}
	if opts.ResponseTimeout <= 0 {
		opts.ResponseTimeout = 10 * time.Second
	}
	if opts.WriteTimeout <= 0 {
		opts.WriteTimeout = 10 * time.Second
	}
	if opts.HealthInterval <= 0 {
		opts.HealthInterval = 5 * time.Second
	}
	if opts.InitialBackoff <= 0 {
		opts.InitialBackoff = 1 * time.Second
	}
	if opts.MaxBackoff <= 0 {
		opts.MaxBackoff = 30 * time.Second
	}
	if opts.Bus == nil {
		opts.Bus = NewEventBus()
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.DialFunc == nil {
		opts.DialFunc = goobs.New
	}

	return &Client{
		opts:   opts,
		logger: opts.Logger.With("component", "obs.client", "instance", opts.Instance),
		bus:    opts.Bus,
		state:  StateDisconnected,
	}
}

// InstanceName returns this client's configured instance name.
func (c *Client) InstanceName() string { return c.opts.Instance }

// Start begins the single background connection supervisor goroutine.
// Safe to call when OBS is not yet running; it reconnects automatically with backoff.
func (c *Client) Start(parentCtx context.Context) error {
	c.lifecycleMu.Lock()
	defer c.lifecycleMu.Unlock()
	if c.running {
		return nil
	}
	ctx, cancel := context.WithCancel(parentCtx)
	c.cancel = cancel
	c.running = true

	c.wg.Add(1)
	go c.supervisorLoop(ctx)
	return nil
}

// ConnectOnce performs a single synchronous dial (useful for `agentic-obs doctor` and `setup`).
func (c *Client) ConnectOnce(ctx context.Context) error {
	conn, err := c.dial()
	if err != nil {
		return err
	}
	c.setConnected(conn)
	return nil
}

// Stop halts the supervisor goroutine and cleanly closes any active OBS connection.
func (c *Client) Stop() error {
	c.lifecycleMu.Lock()
	if !c.running {
		c.lifecycleMu.Unlock()
		c.disconnectConn("")
		return nil
	}
	cancel := c.cancel
	c.running = false
	c.lifecycleMu.Unlock()

	cancel()
	c.disconnectConn("")
	c.wg.Wait()
	return nil
}

// State returns the current connection lifecycle state.
func (c *Client) State() ConnectionState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}

// IsConnected reports whether an active OBS WebSocket session is established.
func (c *Client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state == StateConnected && c.conn != nil
}

// ConnectionStatus returns a snapshot of connectivity and OBS version metadata.
func (c *Client) ConnectionStatus(_ context.Context) ConnectionStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return ConnectionStatus{
		Instance:         c.opts.Instance,
		State:            c.state,
		Connected:        c.state == StateConnected && c.conn != nil,
		Host:             c.opts.Host,
		Port:             c.opts.Port,
		OBSVersion:       c.obsVer,
		WebSocketVersion: c.wsVer,
		Platform:         c.platform,
		LastError:        c.lastErr,
	}
}

func (c *Client) supervisorLoop(ctx context.Context) {
	defer c.wg.Done()

	backoff := c.opts.InitialBackoff
	firstAttempt := true

	for {
		if ctx.Err() != nil {
			c.disconnectConn("")
			return
		}

		if firstAttempt {
			c.setState(StateConnecting, "")
			firstAttempt = false
		} else {
			c.setState(StateReconnecting, "")
		}

		conn, err := c.dial()
		if err != nil {
			c.setState(StateDisconnected, err.Error())
			c.logger.Debug("OBS dial failed; backing off", "addr", c.addr(), "backoff", backoff, "error", err)

			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			backoff = min(backoff*2, c.opts.MaxBackoff)
			continue
		}

		// Connected: reset backoff and monitor session until disconnect or ctx cancel.
		backoff = c.opts.InitialBackoff
		c.setConnected(conn)
		c.logger.Info("connected to OBS", "addr", c.addr())

		c.runSession(ctx, conn)
		c.disconnectConn("connection lost")
	}
}

func (c *Client) runSession(ctx context.Context, conn *goobs.Client) {
	eventsDone := make(chan struct{})
	go func() {
		defer close(eventsDone)
		c.drainEvents(ctx, conn)
	}()

	ticker := time.NewTicker(c.opts.HealthInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			_ = conn.Disconnect()
			<-eventsDone
			return
		case <-eventsDone:
			return
		case <-ticker.C:
			if _, err := conn.General.GetVersion(); err != nil {
				c.logger.Warn("OBS health check failed", "error", err)
				_ = conn.Disconnect()
				<-eventsDone
				return
			}
		}
	}
}

func (c *Client) dial() (*goobs.Client, error) {
	opts := []goobs.Option{
		goobs.WithScheme(c.opts.Scheme),
		goobs.WithResponseTimeoutDuration(c.opts.ResponseTimeout),
		goobs.WithWriteTimeoutDuration(c.opts.WriteTimeout),
		goobs.WithLogger(slogGoobsLogger{logger: c.logger}),
		goobs.WithEventSubscriptions(
			subscriptions.Scenes |
				subscriptions.Outputs |
				subscriptions.Inputs |
				subscriptions.SceneItems |
				subscriptions.Transitions |
				subscriptions.Ui |
				subscriptions.Canvases,
		),
	}
	if c.opts.Password != "" {
		opts = append(opts, goobs.WithPassword(c.opts.Password))
	}
	return c.opts.DialFunc(c.addr(), opts...)
}

func (c *Client) addr() string {
	return fmt.Sprintf("%s:%d", c.opts.Host, c.opts.Port)
}

func (c *Client) setConnected(conn *goobs.Client) {
	var obsVer, wsVer, platform string
	if resp, err := conn.General.GetVersion(); err == nil && resp != nil {
		obsVer = resp.ObsVersion
		wsVer = resp.ObsWebSocketVersion
		platform = resp.Platform
	}

	c.mu.Lock()
	c.conn = conn
	c.state = StateConnected
	c.lastErr = ""
	c.obsVer = obsVer
	c.wsVer = wsVer
	c.platform = platform
	c.mu.Unlock()

	c.bus.Publish(Event{
		Instance: c.opts.Instance,
		Type:     EventConnectionStateChanged,
		Data: map[string]any{
			"state":             string(StateConnected),
			"connected":         true,
			"obs_version":       obsVer,
			"websocket_version": wsVer,
			"platform":          platform,
		},
	})
}

func (c *Client) disconnectConn(reason string) {
	c.mu.Lock()
	conn := c.conn
	prev := c.state
	c.conn = nil
	c.state = StateDisconnected
	if reason != "" {
		c.lastErr = reason
	}
	c.mu.Unlock()

	if conn != nil {
		_ = conn.Disconnect()
	}
	if prev != StateDisconnected {
		c.bus.Publish(Event{
			Instance: c.opts.Instance,
			Type:     EventConnectionStateChanged,
			Data: map[string]any{
				"state":     string(StateDisconnected),
				"connected": false,
				"error":     reason,
			},
		})
	}
}

func (c *Client) setState(state ConnectionState, lastErr string) {
	c.mu.Lock()
	prev := c.state
	c.state = state
	c.lastErr = lastErr
	c.mu.Unlock()

	if prev != state {
		c.bus.Publish(Event{
			Instance: c.opts.Instance,
			Type:     EventConnectionStateChanged,
			Data: map[string]any{
				"state":     string(state),
				"connected": state == StateConnected,
				"error":     lastErr,
			},
		})
	}
}

func (c *Client) connectedClient() (*goobs.Client, error) {
	c.mu.RLock()
	conn := c.conn
	connected := c.state == StateConnected && conn != nil
	c.mu.RUnlock()
	if !connected {
		return nil, fmt.Errorf("OBS instance %q is not connected (state=%s)", c.opts.Instance, c.State())
	}
	return conn, nil
}

// drainEvents reads directly from the concrete conn instance (never touching c.conn unsynchronized).
func (c *Client) drainEvents(ctx context.Context, conn *goobs.Client) {
	for {
		select {
		case <-ctx.Done():
			return
		case raw, ok := <-conn.IncomingEvents:
			if !ok {
				return
			}
			c.dispatchOBSEvent(raw)
		}
	}
}

func (c *Client) dispatchOBSEvent(raw any) {
	publish := func(evType EventType, data map[string]any) {
		c.bus.Publish(Event{
			Instance: c.opts.Instance,
			Type:     evType,
			Data:     data,
		})
	}

	switch e := raw.(type) {
	case *events.SceneCreated:
		publish(EventSceneCreated, map[string]any{"scene_name": e.SceneName})
	case *events.SceneRemoved:
		publish(EventSceneRemoved, map[string]any{"scene_name": e.SceneName})
	case *events.CurrentProgramSceneChanged:
		publish(EventSceneChanged, map[string]any{"scene_name": e.SceneName})
	case *events.CurrentPreviewSceneChanged:
		publish(EventPreviewSceneChanged, map[string]any{"scene_name": e.SceneName})
	case *events.RecordStateChanged:
		switch {
		case e.OutputActive && e.OutputState == "OBS_WEBSOCKET_OUTPUT_STARTED":
			publish(EventRecordingStarted, map[string]any{})
		case !e.OutputActive && e.OutputState == "OBS_WEBSOCKET_OUTPUT_STOPPED":
			publish(EventRecordingStopped, map[string]any{"output_path": e.OutputPath})
		case e.OutputState == "OBS_WEBSOCKET_OUTPUT_PAUSED":
			publish(EventRecordingPaused, map[string]any{})
		case e.OutputState == "OBS_WEBSOCKET_OUTPUT_RESUMED":
			publish(EventRecordingResumed, map[string]any{})
		}
	case *events.RecordFileChanged:
		publish(EventRecordingFileChanged, map[string]any{"new_output_path": e.NewOutputPath})
	case *events.StreamStateChanged:
		if e.OutputActive && e.OutputState == "OBS_WEBSOCKET_OUTPUT_STARTED" {
			publish(EventStreamingStarted, map[string]any{})
		} else if !e.OutputActive && e.OutputState == "OBS_WEBSOCKET_OUTPUT_STOPPED" {
			publish(EventStreamingStopped, map[string]any{})
		}
	case *events.VirtualcamStateChanged:
		if e.OutputActive && e.OutputState == "OBS_WEBSOCKET_OUTPUT_STARTED" {
			publish(EventVirtualCamStarted, map[string]any{})
		} else if !e.OutputActive && e.OutputState == "OBS_WEBSOCKET_OUTPUT_STOPPED" {
			publish(EventVirtualCamStopped, map[string]any{})
		}
	case *events.ReplayBufferSaved:
		publish(EventReplayBufferSaved, map[string]any{"saved_path": e.SavedReplayPath})
	case *events.InputMuteStateChanged:
		publish(EventInputMuteChanged, map[string]any{"input_name": e.InputName, "muted": e.InputMuted})
	case *events.InputVolumeChanged:
		publish(EventInputVolumeChanged, map[string]any{
			"input_name":     e.InputName,
			"volume_mul":     e.InputVolumeMul,
			"volume_db":      e.InputVolumeDb,
			"volume_percent": DBToSliderPercent(e.InputVolumeMul, e.InputVolumeDb),
		})
	case *events.SceneItemEnableStateChanged:
		publish(EventSourceVisibilityChanged, map[string]any{
			"scene_name":    e.SceneName,
			"scene_item_id": int(e.SceneItemId),
			"visible":       e.SceneItemEnabled,
		})
	case *events.SceneTransitionStarted:
		publish(EventTransitionStarted, map[string]any{"transition_name": e.TransitionName})
	case *events.StudioModeStateChanged:
		publish(EventStudioModeChanged, map[string]any{"enabled": e.StudioModeEnabled})
	case *events.CanvasCreated:
		publish(EventCanvasCreated, map[string]any{"canvas_name": e.CanvasName, "canvas_uuid": e.CanvasUuid})
	case *events.CanvasRemoved:
		publish(EventCanvasRemoved, map[string]any{"canvas_name": e.CanvasName, "canvas_uuid": e.CanvasUuid})
	case *events.CanvasNameChanged:
		publish(EventCanvasNameChanged, map[string]any{
			"canvas_name":     e.CanvasName,
			"old_canvas_name": e.OldCanvasName,
			"canvas_uuid":     e.CanvasUuid,
		})
	}
}

// slogGoobsLogger bridges goobs internal logs to slog (never writing to stdout).
type slogGoobsLogger struct {
	logger *slog.Logger
}

func (l slogGoobsLogger) Printf(format string, v ...any) {
	l.logger.Debug(fmt.Sprintf(format, v...))
}
