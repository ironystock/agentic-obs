package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	TriggerTypeEvent    = "event"
	TriggerTypeSchedule = "schedule"
	TriggerTypeManual   = "manual"

	ExecutionStatusRunning   = "running"
	ExecutionStatusCompleted = "completed"
	ExecutionStatusFailed    = "failed"
	ExecutionStatusSkipped   = "skipped"
	ExecutionStatusCancelled = "cancelled"
)

// AutomationRule persists an event-, schedule-, or manual-triggered OBS rule.
type AutomationRule struct {
	ID            int64          `json:"id"`
	Instance      string         `json:"instance"`
	Name          string         `json:"name"`
	Description   string         `json:"description,omitempty"`
	Enabled       bool           `json:"enabled"`
	TriggerType   string         `json:"trigger_type"`
	TriggerConfig map[string]any `json:"trigger_config,omitempty"`
	Actions       []RuleAction   `json:"actions"`
	CooldownMs    int            `json:"cooldown_ms,omitempty"`
	Priority      int            `json:"priority,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	LastRun       *time.Time     `json:"last_run,omitempty"`
	RunCount      int64          `json:"run_count"`
}

// RuleAction is one step in an automation rule.
type RuleAction struct {
	Type       string         `json:"type"`
	Instance   string         `json:"instance,omitempty"` // Optional override for cross-instance rules
	Parameters map[string]any `json:"parameters,omitempty"`
	OnError    string         `json:"on_error,omitempty"` // "continue" or "stop"
}

// RuleExecution records one run of an automation rule.
type RuleExecution struct {
	ID            int64          `json:"id"`
	RuleID        int64          `json:"rule_id"`
	RuleName      string         `json:"rule_name"`
	Instance      string         `json:"instance"`
	TriggerType   string         `json:"trigger_type"`
	TriggerData   map[string]any `json:"trigger_data,omitempty"`
	StartedAt     time.Time      `json:"started_at"`
	CompletedAt   *time.Time     `json:"completed_at,omitempty"`
	Status        string         `json:"status"`
	ActionResults []ActionResult `json:"action_results,omitempty"`
	Error         string         `json:"error,omitempty"`
	DurationMs    int64          `json:"duration_ms"`
}

// ActionResult is the per-step execution outcome.
type ActionResult struct {
	ActionType string `json:"action_type"`
	Index      int    `json:"index"`
	Success    bool   `json:"success"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms"`
}

// CreateAutomationRule inserts a new automation rule.
func (db *DB) CreateAutomationRule(ctx context.Context, rule AutomationRule) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	rule.Instance = defaultInstance(rule.Instance)
	triggerJSON, err := json.Marshal(rule.TriggerConfig)
	if err != nil {
		return 0, fmt.Errorf("marshal trigger_config: %w", err)
	}
	actionsJSON, err := json.Marshal(rule.Actions)
	if err != nil {
		return 0, fmt.Errorf("marshal actions: %w", err)
	}
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}

	res, err := db.conn.ExecContext(ctx, `
		INSERT INTO automation_rules
			(instance, name, description, enabled, trigger_type, trigger_config, actions, cooldown_ms, priority, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, rule.Instance, rule.Name, rule.Description, enabled, rule.TriggerType, string(triggerJSON), string(actionsJSON), rule.CooldownMs, rule.Priority)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return 0, fmt.Errorf("automation rule %q already exists", rule.Name)
		}
		return 0, fmt.Errorf("create automation rule: %w", err)
	}
	return res.LastInsertId()
}

// GetAutomationRuleByName loads a rule by unique name.
func (db *DB) GetAutomationRuleByName(ctx context.Context, name string) (*AutomationRule, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	row := db.conn.QueryRowContext(ctx, `
		SELECT id, instance, name, description, enabled, trigger_type, trigger_config, actions,
		       cooldown_ms, priority, created_at, updated_at, last_run, run_count
		FROM automation_rules WHERE name = ?
	`, name)
	r, err := scanAutomationRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("automation rule %q not found", name)
	}
	return r, err
}

// ListAutomationRules lists rules optionally filtered to enabled-only.
func (db *DB) ListAutomationRules(ctx context.Context, enabledOnly bool) ([]*AutomationRule, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	q := `
		SELECT id, instance, name, description, enabled, trigger_type, trigger_config, actions,
		       cooldown_ms, priority, created_at, updated_at, last_run, run_count
		FROM automation_rules`
	if enabledOnly {
		q += ` WHERE enabled = 1`
	}
	q += ` ORDER BY priority DESC, created_at ASC, id ASC`

	rows, err := db.conn.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list automation rules: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*AutomationRule
	for rows.Next() {
		r, err := scanAutomationRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpdateAutomationRule updates an existing rule by ID.
func (db *DB) UpdateAutomationRule(ctx context.Context, rule AutomationRule) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	rule.Instance = defaultInstance(rule.Instance)
	triggerJSON, err := json.Marshal(rule.TriggerConfig)
	if err != nil {
		return fmt.Errorf("marshal trigger_config: %w", err)
	}
	actionsJSON, err := json.Marshal(rule.Actions)
	if err != nil {
		return fmt.Errorf("marshal actions: %w", err)
	}
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}

	res, err := db.conn.ExecContext(ctx, `
		UPDATE automation_rules
		SET instance = ?, name = ?, description = ?, enabled = ?, trigger_type = ?, trigger_config = ?,
		    actions = ?, cooldown_ms = ?, priority = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, rule.Instance, rule.Name, rule.Description, enabled, rule.TriggerType, string(triggerJSON), string(actionsJSON), rule.CooldownMs, rule.Priority, rule.ID)
	if err != nil {
		return fmt.Errorf("update automation rule: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("automation rule id %d not found", rule.ID)
	}
	return nil
}

// SetAutomationRuleEnabled toggles a rule's enabled flag.
func (db *DB) SetAutomationRuleEnabled(ctx context.Context, id int64, enabled bool) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	val := 0
	if enabled {
		val = 1
	}
	res, err := db.conn.ExecContext(ctx, `
		UPDATE automation_rules SET enabled = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?
	`, val, id)
	if err != nil {
		return fmt.Errorf("set rule enabled: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("automation rule id %d not found", id)
	}
	return nil
}

// DeleteAutomationRule removes a rule and its execution history.
func (db *DB) DeleteAutomationRule(ctx context.Context, id int64) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	res, err := db.conn.ExecContext(ctx, `DELETE FROM automation_rules WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete automation rule: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("automation rule id %d not found", id)
	}
	return nil
}

// RecordRuleExecution inserts a rule execution record and returns its ID.
func (db *DB) RecordRuleExecution(ctx context.Context, exec RuleExecution) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	exec.Instance = defaultInstance(exec.Instance)
	trigJSON, _ := json.Marshal(exec.TriggerData)
	actJSON, _ := json.Marshal(exec.ActionResults)

	res, err := db.conn.ExecContext(ctx, `
		INSERT INTO rule_executions
			(rule_id, rule_name, instance, trigger_type, trigger_data, started_at, completed_at, status, action_results, error, duration_ms)
		VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP, ?, ?, ?, ?, ?)
	`, exec.RuleID, exec.RuleName, exec.Instance, exec.TriggerType, string(trigJSON), exec.CompletedAt, exec.Status, string(actJSON), exec.Error, exec.DurationMs)
	if err != nil {
		return 0, fmt.Errorf("record rule execution: %w", err)
	}
	return res.LastInsertId()
}

// CompleteRuleExecution updates a running execution with final status and increments run_count.
func (db *DB) CompleteRuleExecution(ctx context.Context, id int64, status string, results []ActionResult, errMsg string, durationMs int64) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	actJSON, _ := json.Marshal(results)
	if _, err := db.conn.ExecContext(ctx, `
		UPDATE rule_executions
		SET completed_at = CURRENT_TIMESTAMP, status = ?, action_results = ?, error = ?, duration_ms = ?
		WHERE id = ?
	`, status, string(actJSON), errMsg, durationMs, id); err != nil {
		return fmt.Errorf("complete rule execution: %w", err)
	}

	_, _ = db.conn.ExecContext(ctx, `
		UPDATE automation_rules
		SET last_run = CURRENT_TIMESTAMP, run_count = run_count + 1
		WHERE id = (SELECT rule_id FROM rule_executions WHERE id = ?)
	`, id)
	return nil
}

// ListRuleExecutions lists recent executions, optionally filtered by ruleID.
func (db *DB) ListRuleExecutions(ctx context.Context, ruleID int64, limit int) ([]RuleExecution, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if limit <= 0 || limit > 200 {
		limit = 20
	}

	var rows *sql.Rows
	var err error
	if ruleID > 0 {
		rows, err = db.conn.QueryContext(ctx, `
			SELECT id, rule_id, rule_name, instance, trigger_type, trigger_data, started_at, completed_at, status, action_results, error, duration_ms
			FROM rule_executions WHERE rule_id = ?
			ORDER BY started_at DESC, id DESC LIMIT ?
		`, ruleID, limit)
	} else {
		rows, err = db.conn.QueryContext(ctx, `
			SELECT id, rule_id, rule_name, instance, trigger_type, trigger_data, started_at, completed_at, status, action_results, error, duration_ms
			FROM rule_executions ORDER BY started_at DESC, id DESC LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list rule executions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]RuleExecution, 0)
	for rows.Next() {
		var e RuleExecution
		var trigJSON, actJSON, startedAt string
		var completedAt sql.NullString
		if err := rows.Scan(&e.ID, &e.RuleID, &e.RuleName, &e.Instance, &e.TriggerType, &trigJSON, &startedAt, &completedAt, &e.Status, &actJSON, &e.Error, &e.DurationMs); err != nil {
			return nil, fmt.Errorf("scan rule execution: %w", err)
		}
		if trigJSON != "" {
			_ = json.Unmarshal([]byte(trigJSON), &e.TriggerData)
		}
		if actJSON != "" {
			_ = json.Unmarshal([]byte(actJSON), &e.ActionResults)
		}
		e.StartedAt = parseTimestamp(startedAt)
		if completedAt.Valid {
			t := parseTimestamp(completedAt.String)
			e.CompletedAt = &t
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ClearOldRuleExecutions purges execution records older than olderThan.
func (db *DB) ClearOldRuleExecutions(ctx context.Context, olderThan time.Duration) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	cutoff := time.Now().UTC().Add(-olderThan).Format(time.DateTime)
	res, err := db.conn.ExecContext(ctx, `DELETE FROM rule_executions WHERE started_at < ?`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("clear old rule executions: %w", err)
	}
	return res.RowsAffected()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanAutomationRule(s scanner) (*AutomationRule, error) {
	var r AutomationRule
	var enabled int
	var triggerJSON, actionsJSON, createdAt, updatedAt string
	var lastRun sql.NullString
	if err := s.Scan(&r.ID, &r.Instance, &r.Name, &r.Description, &enabled, &r.TriggerType, &triggerJSON, &actionsJSON,
		&r.CooldownMs, &r.Priority, &createdAt, &updatedAt, &lastRun, &r.RunCount); err != nil {
		return nil, err
	}
	r.Enabled = enabled == 1
	if triggerJSON != "" {
		_ = json.Unmarshal([]byte(triggerJSON), &r.TriggerConfig)
	}
	if actionsJSON != "" {
		_ = json.Unmarshal([]byte(actionsJSON), &r.Actions)
	}
	r.CreatedAt = parseTimestamp(createdAt)
	r.UpdatedAt = parseTimestamp(updatedAt)
	if lastRun.Valid {
		t := parseTimestamp(lastRun.String)
		r.LastRun = &t
	}
	return &r, nil
}
