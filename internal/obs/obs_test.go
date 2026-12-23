package obs

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andreykaipov/goobs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEventBusPubSubAndDropTracking(t *testing.T) {
	bus := NewEventBus()
	ch1, unsub1 := bus.Subscribe(2)
	defer unsub1()
	_, unsub2 := bus.Subscribe(1)
	defer unsub2()

	assert.Equal(t, 2, bus.SubscriberCount())

	bus.Publish(Event{Instance: "default", Type: EventSceneChanged, Data: map[string]any{"scene_name": "Gaming"}})
	bus.Publish(Event{Instance: "default", Type: EventStreamingStarted})

	ev := <-ch1
	assert.Equal(t, EventSceneChanged, ev.Type)
	assert.Equal(t, "default", ev.Instance)

	// ch2 buffer was 1, so the 2nd event should have been counted as dropped without blocking.
	assert.Equal(t, uint64(1), bus.DroppedEvents())

	unsub2()
	assert.Equal(t, 1, bus.SubscriberCount())
}

func TestCatalogAutoDiscovery(t *testing.T) {
	cat := Catalog()
	assert.Greater(t, len(cat), 100, "expected full obs-websocket v5.7+ request catalog")

	for _, name := range []string{
		"GetSceneList",
		"GetCanvasList",
		"CallVendorRequest",
		"SetInputDeinterlaceMode",
		"SetMediaInputCursor",
		"SetSceneItemBlendMode",
		"StartStream",
	} {
		meta, ok := LookupRequest(name)
		require.True(t, ok, "expected %s in auto-discovered catalog", name)
		assert.NotEmpty(t, meta.Category)
	}

	assert.True(t, IsDestructiveRequest("StartStream"))
	assert.True(t, IsDestructiveRequest("RemoveScene"))
	assert.False(t, IsDestructiveRequest("GetSceneList"))
}

func TestAudioLogCurveRoundTrip(t *testing.T) {
	assert.Equal(t, 100.0, DBToSliderPercent(1.0, 0))
	assert.Equal(t, 0.0, DBToSliderPercent(0, -100))
	assert.InDelta(t, 46.4, DBToSliderPercent(0.316, -10), 0.2)

	assert.Equal(t, 0.0, SliderPercentToDB(100))
	assert.Equal(t, -100.0, SliderPercentToDB(0))
	assert.InDelta(t, -9.0, SliderPercentToDB(50), 0.5)
}

func TestSupervisorBackoffAndCleanShutdown(t *testing.T) {
	var attempts atomic.Int32
	bus := NewEventBus()
	client := NewClient(ClientOptions{
		Instance:       "default",
		Host:           "127.0.0.1",
		Port:           4455,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     30 * time.Millisecond,
		Bus:            bus,
		DialFunc: func(addr string, opts ...goobs.Option) (*goobs.Client, error) {
			attempts.Add(1)
			return nil, errors.New("obs offline")
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	require.NoError(t, client.Start(ctx))
	require.Eventually(t, func() bool { return attempts.Load() >= 3 }, time.Second, 10*time.Millisecond)
	assert.False(t, client.IsConnected())

	// Stop must cleanly wait for the single supervisor goroutine without hanging.
	require.NoError(t, client.Stop())
	assert.Equal(t, StateDisconnected, client.State())
}

func TestMultiInstanceManager(t *testing.T) {
	bus := NewEventBus()
	fakeDefault := NewFakeController("default", bus)
	fakeStream := NewFakeController("stream-pc", bus)

	mgr := NewManagerWithControllers("default", map[string]Controller{
		"default":   fakeDefault,
		"stream-pc": fakeStream,
	}, bus, nil)

	c, name, err := mgr.Get("")
	require.NoError(t, err)
	assert.Equal(t, "default", name)
	assert.Equal(t, fakeDefault, c)

	c2, name2, err := mgr.Get("stream-pc")
	require.NoError(t, err)
	assert.Equal(t, "stream-pc", name2)
	assert.Equal(t, fakeStream, c2)

	_, _, err = mgr.Get("nonexistent")
	assert.Error(t, err)

	statuses := mgr.StatusAll(context.Background())
	assert.Len(t, statuses, 2)
	assert.Equal(t, "default", statuses[0].Instance)
	assert.Equal(t, "stream-pc", statuses[1].Instance)
}
