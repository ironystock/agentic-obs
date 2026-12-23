package screenshot

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManagerCapturesBinaryBLOBs(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, storage.Options{Path: filepath.Join(t.TempDir(), "shots.sqlite")})
	require.NoError(t, err)
	defer db.Close()

	bus := obs.NewEventBus()
	fake := obs.NewFakeController("default", bus)
	obsMgr := obs.NewManagerWithControllers("default", map[string]obs.Controller{"default": fake}, bus, nil)

	id, err := db.CreateScreenshotSource(ctx, storage.ScreenshotSource{
		Instance:    "default",
		Name:        "live-feed",
		SourceName:  "Gaming",
		CadenceMs:   250,
		ImageFormat: "png",
		Enabled:     true,
	})
	require.NoError(t, err)

	mgr := NewManager(obsMgr, db, Options{
		MaxScreenshotsPerSource: 2,
		CleanupInterval:         100 * time.Millisecond,
	})
	require.NoError(t, mgr.Start(ctx))
	defer mgr.Stop()

	assert.Equal(t, 1, mgr.WorkerCount())

	require.Eventually(t, func() bool {
		shot, err := db.GetLatestScreenshot(ctx, id)
		return err == nil && len(shot.ImageData) > 0 && shot.MimeType == "image/png"
	}, time.Second, 25*time.Millisecond)

	require.NoError(t, mgr.UpdateCadence(id, 500))
	mgr.RemoveSource(id)
	assert.Equal(t, 0, mgr.WorkerCount())
}
