// Package screenshot coordinates periodic binary-BLOB screenshot capture workers
// across one or more OBS Studio instances with backoff and automatic pruning.
package screenshot

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
)

// Options configures the Screenshot Manager.
type Options struct {
	MaxScreenshotsPerSource int
	CleanupInterval         time.Duration
	Logger                  *slog.Logger
}

// Manager supervises per-source capture workers and retention pruning.
type Manager struct {
	obsMgr *obs.Manager
	db     *storage.DB
	opts   Options
	logger *slog.Logger

	mu      sync.RWMutex
	workers map[int64]*worker
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	running bool
}

// NewManager creates a new Screenshot Manager.
func NewManager(obsMgr *obs.Manager, db *storage.DB, opts Options) *Manager {
	if opts.MaxScreenshotsPerSource <= 0 {
		opts.MaxScreenshotsPerSource = 10
	}
	if opts.CleanupInterval <= 0 {
		opts.CleanupInterval = time.Minute
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Manager{
		obsMgr:  obsMgr,
		db:      db,
		opts:    opts,
		logger:  opts.Logger.With("component", "screenshot.manager"),
		workers: make(map[int64]*worker),
	}
}

// Start loads enabled screenshot sources from SQLite and starts capture workers + retention cleanup.
func (m *Manager) Start(parentCtx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return nil
	}

	m.ctx, m.cancel = context.WithCancel(parentCtx)
	m.running = true

	sources, err := m.db.ListScreenshotSources(m.ctx, "")
	if err != nil {
		m.running = false
		m.cancel()
		return fmt.Errorf("load screenshot sources: %w", err)
	}
	for _, s := range sources {
		if s.Enabled {
			m.startWorkerLocked(s)
		}
	}

	m.wg.Add(1)
	go m.cleanupLoop()
	return nil
}

// Stop terminates all capture workers and waits cleanly for exit.
func (m *Manager) Stop() {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	m.running = false
	m.cancel()
	m.mu.Unlock()

	m.wg.Wait()

	m.mu.Lock()
	m.workers = make(map[int64]*worker)
	m.mu.Unlock()
}

// AddSource starts capturing for a newly created screenshot source.
func (m *Manager) AddSource(src *storage.ScreenshotSource) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running {
		return nil
	}
	if prev, ok := m.workers[src.ID]; ok {
		prev.stop()
		delete(m.workers, src.ID)
	}
	if src.Enabled {
		m.startWorkerLocked(src)
	}
	return nil
}

// RemoveSource stops the worker for source ID.
func (m *Manager) RemoveSource(id int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w, ok := m.workers[id]; ok {
		w.stop()
		delete(m.workers, id)
	}
}

// UpdateCadence dynamically adjusts the capture cadence of a running worker.
func (m *Manager) UpdateCadence(id int64, cadenceMs int) error {
	m.mu.RLock()
	w, ok := m.workers[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("no worker running for screenshot source %d", id)
	}
	if cadenceMs < 250 {
		cadenceMs = 250
	}
	w.setCadence(time.Duration(cadenceMs) * time.Millisecond)
	return nil
}

// WorkerCount returns the number of active capture workers.
func (m *Manager) WorkerCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.workers)
}

func (m *Manager) startWorkerLocked(src *storage.ScreenshotSource) {
	w := newWorker(m.ctx, m.obsMgr, m.db, src, m.logger)
	m.workers[src.ID] = w
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		w.run()
	}()
}

func (m *Manager) cleanupLoop() {
	defer m.wg.Done()
	ticker := time.NewTicker(m.opts.CleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			sources, err := m.db.ListScreenshotSources(m.ctx, "")
			if err != nil {
				continue
			}
			for _, src := range sources {
				_, _ = m.db.DeleteOldScreenshots(m.ctx, src.ID, m.opts.MaxScreenshotsPerSource)
			}
		}
	}
}

type worker struct {
	ctx    context.Context
	cancel context.CancelFunc
	obsMgr *obs.Manager
	db     *storage.DB
	src    *storage.ScreenshotSource
	logger *slog.Logger

	mu       sync.RWMutex
	cadence  time.Duration
	failures int
}

func newWorker(parent context.Context, obsMgr *obs.Manager, db *storage.DB, src *storage.ScreenshotSource, logger *slog.Logger) *worker {
	ctx, cancel := context.WithCancel(parent)
	cadence := time.Duration(src.CadenceMs) * time.Millisecond
	if cadence < 250*time.Millisecond {
		cadence = 250 * time.Millisecond
	}
	return &worker{
		ctx:     ctx,
		cancel:  cancel,
		obsMgr:  obsMgr,
		db:      db,
		src:     src,
		logger:  logger.With("source", src.Name, "instance", src.Instance),
		cadence: cadence,
	}
}

func (w *worker) stop() { w.cancel() }

func (w *worker) setCadence(d time.Duration) {
	w.mu.Lock()
	w.cadence = d
	w.mu.Unlock()
}

func (w *worker) getCadence() time.Duration {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.cadence
}

func (w *worker) run() {
	w.capture()
	cur := w.getCadence()
	timer := time.NewTimer(cur)
	defer timer.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-timer.C:
			ok := w.capture()
			next := w.getCadence()
			if !ok {
				w.failures = min(w.failures+1, 5)
				next = min(next*(1<<w.failures), time.Minute)
			} else {
				w.failures = 0
			}
			timer.Reset(next)
		}
	}
}

func (w *worker) capture() bool {
	ctrl, _, err := w.obsMgr.Get(w.src.Instance)
	if err != nil || !ctrl.IsConnected() {
		return false
	}
	data, mime, err := ctrl.TakeScreenshot(w.ctx, obs.ScreenshotOptions{
		SourceName: w.src.SourceName,
		Format:     w.src.ImageFormat,
		Width:      w.src.ImageWidth,
		Height:     w.src.ImageHeight,
		Quality:    w.src.Quality,
	})
	if err != nil {
		w.logger.Debug("screenshot capture failed", "error", err)
		return false
	}
	_, err = w.db.SaveScreenshot(w.ctx, storage.Screenshot{
		SourceID:  w.src.ID,
		ImageData: data,
		MimeType:  mime,
		SizeBytes: len(data),
	})
	if err != nil {
		w.logger.Warn("save screenshot failed", "error", err)
		return false
	}
	return true
}
