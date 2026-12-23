package obs

import (
	"sync"
	"sync/atomic"
	"time"
)

// EventType identifies a normalized OBS Studio or connection lifecycle event.
type EventType string

const (
	EventConnectionStateChanged EventType = "connection_state_changed"

	// Scene events
	EventSceneChanged        EventType = "scene_changed"
	EventSceneCreated        EventType = "scene_created"
	EventSceneRemoved        EventType = "scene_removed"
	EventPreviewSceneChanged EventType = "preview_scene_changed"

	// Recording events
	EventRecordingStarted     EventType = "recording_started"
	EventRecordingStopped     EventType = "recording_stopped"
	EventRecordingPaused      EventType = "recording_paused"
	EventRecordingResumed     EventType = "recording_resumed"
	EventRecordingFileChanged EventType = "recording_file_changed"

	// Streaming & output events
	EventStreamingStarted  EventType = "streaming_started"
	EventStreamingStopped  EventType = "streaming_stopped"
	EventVirtualCamStarted EventType = "virtual_cam_started"
	EventVirtualCamStopped EventType = "virtual_cam_stopped"
	EventReplayBufferSaved EventType = "replay_buffer_saved"

	// Audio & scene item events
	EventInputMuteChanged        EventType = "input_mute_changed"
	EventInputVolumeChanged      EventType = "input_volume_changed"
	EventSourceVisibilityChanged EventType = "source_visibility_changed"

	// Transitions & studio mode
	EventTransitionStarted EventType = "transition_started"
	EventStudioModeChanged EventType = "studio_mode_changed"

	// OBS 30–33 multi-canvas events
	EventCanvasCreated     EventType = "canvas_created"
	EventCanvasRemoved     EventType = "canvas_removed"
	EventCanvasNameChanged EventType = "canvas_name_changed"
)

// Event is a normalized, instance-tagged broadcast event flowing through EventBus.
type Event struct {
	Instance  string         `json:"instance"`
	Type      EventType      `json:"type"`
	Timestamp time.Time      `json:"timestamp"`
	Data      map[string]any `json:"data,omitempty"`
}

// EventBus fans out OBS events concurrently to MCP, Automation, Web SSE, and TUI consumers.
type EventBus struct {
	mu      sync.RWMutex
	nextID  uint64
	subs    map[uint64]chan Event
	dropped atomic.Uint64
}

// NewEventBus creates a new pub/sub EventBus.
func NewEventBus() *EventBus {
	return &EventBus{
		subs: make(map[uint64]chan Event),
	}
}

// Subscribe registers a buffered event channel and returns an unsubscribe cleanup func.
func (b *EventBus) Subscribe(buffer int) (<-chan Event, func()) {
	if buffer <= 0 {
		buffer = 64
	}
	ch := make(chan Event, buffer)

	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.subs[id] = ch
	b.mu.Unlock()

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			b.mu.Lock()
			if c, ok := b.subs[id]; ok {
				delete(b.subs, id)
				close(c)
			}
			b.mu.Unlock()
		})
	}
	return ch, unsub
}

// Publish broadcasts ev to all active subscribers without blocking slow consumers.
func (b *EventBus) Publish(ev Event) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}

	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs {
		select {
		case ch <- ev:
		default:
			b.dropped.Add(1)
		}
	}
}

// SubscriberCount returns the number of active subscribers.
func (b *EventBus) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subs)
}

// DroppedEvents returns the cumulative count of events dropped due to full subscriber buffers.
func (b *EventBus) DroppedEvents() uint64 {
	return b.dropped.Load()
}
