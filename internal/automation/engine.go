package automation

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ironystock/agentic-obs/v2/internal/obs"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
)

// Options configures the AutomationEngine.
type Options struct {
	ExecutionRetention     time.Duration
	RetentionSweepInterval time.Duration
	EventBufferSize        int
	Logger                 *slog.Logger
}

// Engine evaluates OBS events and cron schedules, executing matching rules with
// dispatch-time cooldown enforcement, graceful WaitGroup shutdown, and retention sweeps.
type Engine struct {
	mu        sync.RWMutex
	ctx       context.Context
	cancel    context.CancelFunc
	db        *storage.DB
	obsMgr    *obs.Manager
	executor  *Executor
	scheduler *ScheduleManager
	logger    *slog.Logger

	rules     map[int64]*Rule
	cooldowns map[int64]time.Time

	eventChan chan obs.Event
	unsubBus  func()
	wg        sync.WaitGroup
	running   bool

	droppedEvents          atomic.Uint64
	executionRetention     time.Duration
	retentionSweepInterval time.Duration
}

// NewEngine constructs a new Automation Engine wired to SQLite storage and the multi-instance OBS Manager.
func NewEngine(db *storage.DB, obsMgr *obs.Manager, opts Options) *Engine {
	if opts.ExecutionRetention <= 0 {
		opts.ExecutionRetention = 30 * 24 * time.Hour
	}
	if opts.RetentionSweepInterval <= 0 {
		opts.RetentionSweepInterval = time.Hour
	}
	if opts.EventBufferSize <= 0 {
		opts.EventBufferSize = 256
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}

	return &Engine{
		db:                     db,
		obsMgr:                 obsMgr,
		executor:               NewExecutor(obsMgr, opts.Logger),
		logger:                 opts.Logger.With("component", "automation.engine"),
		rules:                  make(map[int64]*Rule),
		cooldowns:              make(map[int64]time.Time),
		eventChan:              make(chan obs.Event, opts.EventBufferSize),
		executionRetention:     opts.ExecutionRetention,
		retentionSweepInterval: opts.RetentionSweepInterval,
	}
}

// Start loads enabled rules, subscribes to the OBS EventBus, and starts scheduler + sweeper goroutines.
func (e *Engine) Start(parentCtx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return nil
	}

	e.ctx, e.cancel = context.WithCancel(parentCtx)
	if err := e.loadRulesLocked(e.ctx); err != nil {
		return err
	}

	e.scheduler = NewScheduleManager(e.executeScheduledRule, e.logger)
	e.scheduler.Start()
	for _, r := range e.rules {
		if r.Enabled && r.TriggerType == TriggerTypeSchedule {
			if err := e.scheduler.Schedule(r); err != nil {
				e.logger.Warn("failed to schedule automation rule", "rule", r.Name, "error", err)
			}
		}
	}

	// Bridge OBS EventBus -> internal bounded eventChan.
	if e.obsMgr != nil && e.obsMgr.Bus() != nil {
		busCh, unsub := e.obsMgr.Bus().Subscribe(cap(e.eventChan))
		e.unsubBus = unsub
		e.wg.Add(1)
		go e.bridgeBus(busCh)
	}

	e.wg.Add(1)
	go e.processEvents()

	e.wg.Add(1)
	go e.retentionSweeper()

	e.running = true
	e.logger.Info("automation engine started", "rules", len(e.rules))
	return nil
}

// Stop gracefully shuts down the engine and waits for all in-flight rule executions.
func (e *Engine) Stop() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	e.running = false
	cancel := e.cancel
	unsub := e.unsubBus
	sched := e.scheduler
	e.mu.Unlock()

	if unsub != nil {
		unsub()
	}
	if cancel != nil {
		cancel()
	}
	if sched != nil {
		sched.Stop()
	}
	e.wg.Wait()
	e.logger.Info("automation engine stopped")
}

// IsRunning reports whether the engine is active.
func (e *Engine) IsRunning() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.running
}

// HandleEvent submits an OBS event directly into the engine's non-blocking queue.
func (e *Engine) HandleEvent(ev obs.Event) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	select {
	case e.eventChan <- ev:
	default:
		dropped := e.droppedEvents.Add(1)
		e.logger.Warn("automation event queue full; dropping event", "type", ev.Type, "dropped_total", dropped)
	}
}

// DroppedEventsTotal returns cumulative dropped events due to queue saturation.
func (e *Engine) DroppedEventsTotal() uint64 {
	return e.droppedEvents.Load()
}

// ReloadRules refreshes the in-memory rule cache and cron schedules from SQLite.
func (e *Engine) ReloadRules(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := e.loadRulesLocked(ctx); err != nil {
		return err
	}
	if e.scheduler != nil {
		for id := range e.rules {
			e.scheduler.Unschedule(id)
		}
		for _, r := range e.rules {
			if r.Enabled && r.TriggerType == TriggerTypeSchedule {
				_ = e.scheduler.Schedule(r)
			}
		}
	}
	return nil
}

// ExecuteRuleByName runs a rule synchronously (supporting caller context cancellation and MCP Task progress).
func (e *Engine) ExecuteRuleByName(ctx context.Context, name string, progress ProgressFunc) (*ExecutionResult, error) {
	rule, err := e.db.GetAutomationRuleByName(ctx, name)
	if err != nil {
		return nil, err
	}
	return e.runRule(ctx, rule, TriggerTypeManual, nil, progress), nil
}

// RunRetentionSweep immediately purges execution rows older than the configured retention period.
func (e *Engine) RunRetentionSweep(ctx context.Context) (int64, error) {
	e.mu.RLock()
	ret := e.executionRetention
	e.mu.RUnlock()
	if ret <= 0 {
		return 0, nil
	}
	return e.db.ClearOldRuleExecutions(ctx, ret)
}

func (e *Engine) loadRulesLocked(ctx context.Context) error {
	rules, err := e.db.ListAutomationRules(ctx, true)
	if err != nil {
		return fmt.Errorf("load automation rules: %w", err)
	}
	next := make(map[int64]*Rule, len(rules))
	for _, r := range rules {
		next[r.ID] = r
	}
	e.rules = next
	return nil
}

func (e *Engine) bridgeBus(busCh <-chan obs.Event) {
	defer e.wg.Done()
	for {
		select {
		case <-e.ctx.Done():
			return
		case ev, ok := <-busCh:
			if !ok {
				return
			}
			e.HandleEvent(ev)
		}
	}
}

func (e *Engine) processEvents() {
	defer e.wg.Done()
	for {
		select {
		case <-e.ctx.Done():
			return
		case ev := <-e.eventChan:
			e.dispatchEvent(ev)
		}
	}
}

func (e *Engine) dispatchEvent(ev obs.Event) {
	e.mu.Lock()
	var matched []*Rule
	for _, r := range e.rules {
		if !r.Enabled || r.TriggerType != TriggerTypeEvent {
			continue
		}
		if r.Instance != "" && r.Instance != "*" && ev.Instance != "" && r.Instance != ev.Instance {
			continue
		}
		if ruleEventType(r) != string(ev.Type) {
			continue
		}
		if !matchesFilter(ruleEventFilter(r), ev.Data) {
			continue
		}
		// Dispatch-time cooldown reservation (prevents concurrent double-fire races).
		if r.CooldownMs > 0 {
			if last, ok := e.cooldowns[r.ID]; ok && time.Since(last) < time.Duration(r.CooldownMs)*time.Millisecond {
				continue
			}
			e.cooldowns[r.ID] = time.Now()
		}
		cp := *r
		matched = append(matched, &cp)
	}
	e.mu.Unlock()

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Priority > matched[j].Priority
	})

	for _, rule := range matched {
		e.wg.Add(1)
		go func(r *Rule) {
			defer e.wg.Done()
			e.runRule(e.ctx, r, TriggerTypeEvent, ev.Data, nil)
		}(rule)
	}
}

func (e *Engine) executeScheduledRule(rule *Rule) {
	e.mu.RLock()
	running := e.running
	ctx := e.ctx
	e.mu.RUnlock()
	if !running || ctx == nil {
		return
	}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.runRule(ctx, rule, TriggerTypeSchedule, nil, nil)
	}()
}

func (e *Engine) runRule(ctx context.Context, rule *Rule, triggerType string, triggerData map[string]any, progress ProgressFunc) *ExecutionResult {
	start := time.Now()
	execID, _ := e.db.RecordRuleExecution(context.Background(), storage.RuleExecution{
		RuleID:      rule.ID,
		RuleName:    rule.Name,
		Instance:    rule.Instance,
		TriggerType: triggerType,
		TriggerData: triggerData,
		Status:      storage.ExecutionStatusRunning,
	})

	results := make([]ActionResult, 0, len(rule.Actions))
	status := storage.ExecutionStatusCompleted
	errMsg := ""

	for i, action := range rule.Actions {
		if ctx.Err() != nil {
			status = storage.ExecutionStatusCancelled
			errMsg = ctx.Err().Error()
			break
		}
		if progress != nil {
			progress(i, len(rule.Actions), action.Type)
		}

		ar := e.executor.ExecuteAction(ctx, rule.Instance, action, i)
		results = append(results, ar)
		if !ar.Success {
			if ctx.Err() != nil {
				status = storage.ExecutionStatusCancelled
				errMsg = ctx.Err().Error()
				break
			}
			if actionOnError(action) == ActionErrorStop {
				status = storage.ExecutionStatusFailed
				errMsg = ar.Error
				break
			}
			if errMsg == "" {
				errMsg = ar.Error
			}
		}
	}

	if progress != nil && status == storage.ExecutionStatusCompleted {
		progress(len(rule.Actions), len(rule.Actions), "done")
	}

	durationMs := time.Since(start).Milliseconds()
	_ = e.db.CompleteRuleExecution(context.Background(), execID, status, results, errMsg, durationMs)

	return &ExecutionResult{
		ExecutionID:   execID,
		RuleID:        rule.ID,
		RuleName:      rule.Name,
		Instance:      rule.Instance,
		TriggerType:   triggerType,
		TriggerData:   triggerData,
		StartedAt:     start,
		CompletedAt:   time.Now(),
		Status:        status,
		ActionResults: results,
		Error:         errMsg,
		DurationMs:    durationMs,
	}
}

func (e *Engine) retentionSweeper() {
	defer e.wg.Done()
	ticker := time.NewTicker(e.retentionSweepInterval)
	defer ticker.Stop()

	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
			if deleted, err := e.RunRetentionSweep(e.ctx); err != nil && e.ctx.Err() == nil {
				e.logger.Warn("automation retention sweep failed", "error", err)
			} else if deleted > 0 {
				e.logger.Info("automation retention sweep completed", "deleted", deleted)
			}
		}
	}
}

func matchesFilter(filter, data map[string]any) bool {
	if len(filter) == 0 {
		return true
	}
	for k, expected := range filter {
		actual, ok := data[k]
		if !ok || fmt.Sprint(actual) != fmt.Sprint(expected) {
			return false
		}
	}
	return true
}
