package obs

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/ironystock/agentic-obs/v2/internal/config"
)

// Manager supervises one or more named OBS Studio instances behind a single EventBus.
// Single-instance users simply leave instance="" and transparently hit DefaultInstance.
type Manager struct {
	mu          sync.RWMutex
	defaultName string
	instances   map[string]Controller
	bus         *EventBus
	logger      *slog.Logger
	ctx         context.Context
	started     bool
}

// NewManager constructs a multi-instance OBS Manager from unified config.
func NewManager(cfg config.OBSConfig, bus *EventBus, logger *slog.Logger) *Manager {
	if bus == nil {
		bus = NewEventBus()
	}
	if logger == nil {
		logger = slog.Default()
	}
	defName := cfg.DefaultInstance
	if defName == "" {
		defName = config.DefaultInstanceName
	}

	m := &Manager{
		defaultName: defName,
		instances:   make(map[string]Controller, len(cfg.Instances)),
		bus:         bus,
		logger:      logger.With("component", "obs.manager"),
	}

	for name, ic := range cfg.Instances {
		client := NewClient(ClientOptions{
			Instance:        name,
			Host:            ic.Host,
			Port:            ic.Port,
			Scheme:          ic.Scheme,
			Password:        ic.Password,
			ResponseTimeout: cfg.ResponseTimeout.Duration,
			WriteTimeout:    cfg.WriteTimeout.Duration,
			Bus:             bus,
			Logger:          logger,
		})
		m.instances[name] = client
	}
	return m
}

// NewManagerWithControllers constructs a Manager with pre-built controllers (ideal for testing).
func NewManagerWithControllers(defaultName string, controllers map[string]Controller, bus *EventBus, logger *slog.Logger) *Manager {
	if bus == nil {
		bus = NewEventBus()
	}
	if logger == nil {
		logger = slog.Default()
	}
	if defaultName == "" {
		defaultName = config.DefaultInstanceName
	}
	cp := make(map[string]Controller, len(controllers))
	for k, v := range controllers {
		cp[k] = v
	}
	return &Manager{
		defaultName: defaultName,
		instances:   cp,
		bus:         bus,
		logger:      logger.With("component", "obs.manager"),
	}
}

// Bus returns the shared pub/sub EventBus across all OBS instances.
func (m *Manager) Bus() *EventBus {
	return m.bus
}

// DefaultInstance returns the configured default instance name.
func (m *Manager) DefaultInstance() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.defaultName
}

// Start launches non-blocking connection supervisors for every configured OBS instance.
// It never fails fatally if OBS Studio is closed at startup; supervisors auto-connect lazily.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	controllers := make([]Controller, 0, len(m.instances))
	for _, c := range m.instances {
		controllers = append(controllers, c)
	}
	m.mu.Unlock()

	for _, c := range controllers {
		if err := c.Start(ctx); err != nil {
			m.logger.Warn("failed to start OBS supervisor", "instance", c.InstanceName(), "error", err)
		}
	}
	return nil
}

// Stop shuts down all OBS instance supervisors cleanly.
func (m *Manager) Stop() error {
	m.mu.Lock()
	m.started = false
	controllers := make([]Controller, 0, len(m.instances))
	for _, c := range m.instances {
		controllers = append(controllers, c)
	}
	m.mu.Unlock()

	var firstErr error
	for _, c := range controllers {
		if err := c.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Get resolves instance (defaulting when empty) to its Controller and canonical name.
func (m *Manager) Get(instance string) (Controller, string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	name := instance
	if name == "" {
		name = m.defaultName
	}
	c, ok := m.instances[name]
	if !ok {
		return nil, "", fmt.Errorf("unknown OBS instance %q (configured: %v)", name, m.namesLocked())
	}
	return c, name, nil
}

// UpsertInstance adds or replaces an OBS instance supervisor at runtime (e.g. after /setup).
func (m *Manager) UpsertInstance(name string, opts ClientOptions) error {
	opts.Instance = name
	opts.Bus = m.bus
	if opts.Logger == nil {
		opts.Logger = m.logger
	}
	client := NewClient(opts)

	m.mu.Lock()
	old, existed := m.instances[name]
	m.instances[name] = client
	ctx := m.ctx
	started := m.started
	m.mu.Unlock()

	if existed && old != nil {
		_ = old.Stop()
	}
	if started && ctx != nil {
		return client.Start(ctx)
	}
	return nil
}

// Names returns the sorted list of managed OBS instance names.
func (m *Manager) Names() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.namesLocked()
}

func (m *Manager) namesLocked() []string {
	names := make([]string, 0, len(m.instances))
	for name := range m.instances {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// StatusAll returns ConnectionStatus snapshots for every managed instance in sorted order.
func (m *Manager) StatusAll(ctx context.Context) []ConnectionStatus {
	m.mu.RLock()
	names := m.namesLocked()
	controllers := make([]Controller, 0, len(names))
	for _, n := range names {
		controllers = append(controllers, m.instances[n])
	}
	m.mu.RUnlock()

	out := make([]ConnectionStatus, 0, len(controllers))
	for _, c := range controllers {
		out = append(out, c.ConnectionStatus(ctx))
	}
	return out
}
