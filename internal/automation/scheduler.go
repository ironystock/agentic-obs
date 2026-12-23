package automation

import (
	"fmt"
	"log/slog"
	"sync"

	"github.com/robfig/cron/v3"
)

// ScheduleManager manages cron-scheduled automation rules.
type ScheduleManager struct {
	mu       sync.RWMutex
	cron     *cron.Cron
	ruleJobs map[int64]cron.EntryID
	onFire   func(rule *Rule)
	logger   *slog.Logger
	running  bool
}

// NewScheduleManager constructs a new cron scheduler.
func NewScheduleManager(onFire func(rule *Rule), logger *slog.Logger) *ScheduleManager {
	if logger == nil {
		logger = slog.Default()
	}
	return &ScheduleManager{
		cron:     cron.New(cron.WithSeconds()),
		ruleJobs: make(map[int64]cron.EntryID),
		onFire:   onFire,
		logger:   logger.With("component", "automation.scheduler"),
	}
}

func (sm *ScheduleManager) Start() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if sm.running {
		return
	}
	sm.cron.Start()
	sm.running = true
}

func (sm *ScheduleManager) Stop() {
	sm.mu.Lock()
	if !sm.running {
		sm.mu.Unlock()
		return
	}
	sm.running = false
	sm.mu.Unlock()

	ctx := sm.cron.Stop()
	<-ctx.Done()
}

func (sm *ScheduleManager) Schedule(rule *Rule) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	expr := ruleSchedule(rule)
	if expr == "" {
		return fmt.Errorf("rule %q has no schedule expression", rule.Name)
	}
	if prev, ok := sm.ruleJobs[rule.ID]; ok {
		sm.cron.Remove(prev)
	}

	cp := *rule
	entryID, err := sm.cron.AddFunc("0 "+expr, func() {
		sm.onFire(&cp)
	})
	if err != nil {
		return fmt.Errorf("invalid cron expression %q: %w", expr, err)
	}
	sm.ruleJobs[rule.ID] = entryID
	return nil
}

func (sm *ScheduleManager) Unschedule(ruleID int64) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if id, ok := sm.ruleJobs[ruleID]; ok {
		sm.cron.Remove(id)
		delete(sm.ruleJobs, ruleID)
	}
}

func (sm *ScheduleManager) ScheduledCount() int {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return len(sm.ruleJobs)
}

// ValidateCronExpression verifies a standard 5-field cron expression.
func ValidateCronExpression(expr string) error {
	parser := cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	if _, err := parser.Parse("0 " + expr); err != nil {
		return fmt.Errorf("invalid cron expression %q: %w", expr, err)
	}
	return nil
}
