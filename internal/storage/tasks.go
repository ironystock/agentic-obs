package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Task status values aligned with io.modelcontextprotocol/tasks (SEP-2663).
const (
	TaskStatusWorking       = "working"
	TaskStatusInputRequired = "input_required"
	TaskStatusCompleted     = "completed"
	TaskStatusFailed        = "failed"
	TaskStatusCancelled     = "cancelled"
)

// MCPTask represents a durable asynchronous MCP task handle.
type MCPTask struct {
	ID          string     `json:"taskId"`
	Kind        string     `json:"kind"`
	Instance    string     `json:"instance"`
	Status      string     `json:"status"`
	Progress    float64    `json:"progress"`
	Message     string     `json:"statusMessage,omitempty"`
	InputJSON   string     `json:"input,omitempty"`
	ResultJSON  string     `json:"result,omitempty"`
	Error       string     `json:"error,omitempty"`
	TTLSeconds  int        `json:"ttl"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"lastUpdatedAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

// CreateTask inserts a new durable MCP task record.
func (db *DB) CreateTask(ctx context.Context, task MCPTask) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	task.Instance = defaultInstance(task.Instance)
	if task.Status == "" {
		task.Status = TaskStatusWorking
	}
	if task.TTLSeconds <= 0 {
		task.TTLSeconds = 3600
	}
	_, err := db.conn.ExecContext(ctx, `
		INSERT INTO mcp_tasks (id, kind, instance, status, progress, message, input_json, result_json, error, ttl_seconds, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, task.ID, task.Kind, task.Instance, task.Status, task.Progress, task.Message, task.InputJSON, task.ResultJSON, task.Error, task.TTLSeconds)
	if err != nil {
		return fmt.Errorf("create task %s: %w", task.ID, err)
	}
	return nil
}

// UpdateTask updates a task's status, progress, message, result, or error.
func (db *DB) UpdateTask(ctx context.Context, id, status string, progress float64, message, resultJSON, errMsg string) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	isTerminal := status == TaskStatusCompleted || status == TaskStatusFailed || status == TaskStatusCancelled
	var err error
	if isTerminal {
		_, err = db.conn.ExecContext(ctx, `
			UPDATE mcp_tasks
			SET status = ?, progress = ?, message = ?, result_json = ?, error = ?, updated_at = CURRENT_TIMESTAMP, completed_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, status, progress, message, resultJSON, errMsg, id)
	} else {
		_, err = db.conn.ExecContext(ctx, `
			UPDATE mcp_tasks
			SET status = ?, progress = ?, message = ?, result_json = ?, error = ?, updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, status, progress, message, resultJSON, errMsg, id)
	}
	if err != nil {
		return fmt.Errorf("update task %s: %w", id, err)
	}
	return nil
}

// GetTask loads a durable MCP task by ID.
func (db *DB) GetTask(ctx context.Context, id string) (*MCPTask, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	var t MCPTask
	var createdAt, updatedAt string
	var completedAt sql.NullString
	err := db.conn.QueryRowContext(ctx, `
		SELECT id, kind, instance, status, progress, message, input_json, result_json, error, ttl_seconds, created_at, updated_at, completed_at
		FROM mcp_tasks WHERE id = ?
	`, id).Scan(&t.ID, &t.Kind, &t.Instance, &t.Status, &t.Progress, &t.Message, &t.InputJSON, &t.ResultJSON, &t.Error, &t.TTLSeconds, &createdAt, &updatedAt, &completedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("task %q not found", id)
	}
	if err != nil {
		return nil, fmt.Errorf("get task %s: %w", id, err)
	}
	t.CreatedAt = parseTimestamp(createdAt)
	t.UpdatedAt = parseTimestamp(updatedAt)
	if completedAt.Valid {
		ct := parseTimestamp(completedAt.String)
		t.CompletedAt = &ct
	}
	return &t, nil
}

// ListTasks returns recent MCP tasks optionally filtered by status.
func (db *DB) ListTasks(ctx context.Context, status string, limit int) ([]MCPTask, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if status != "" {
		rows, err = db.conn.QueryContext(ctx, `
			SELECT id, kind, instance, status, progress, message, input_json, result_json, error, ttl_seconds, created_at, updated_at, completed_at
			FROM mcp_tasks WHERE status = ? ORDER BY updated_at DESC LIMIT ?
		`, status, limit)
	} else {
		rows, err = db.conn.QueryContext(ctx, `
			SELECT id, kind, instance, status, progress, message, input_json, result_json, error, ttl_seconds, created_at, updated_at, completed_at
			FROM mcp_tasks ORDER BY updated_at DESC LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]MCPTask, 0)
	for rows.Next() {
		var t MCPTask
		var createdAt, updatedAt string
		var completedAt sql.NullString
		if err := rows.Scan(&t.ID, &t.Kind, &t.Instance, &t.Status, &t.Progress, &t.Message, &t.InputJSON, &t.ResultJSON, &t.Error, &t.TTLSeconds, &createdAt, &updatedAt, &completedAt); err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		t.CreatedAt = parseTimestamp(createdAt)
		t.UpdatedAt = parseTimestamp(updatedAt)
		if completedAt.Valid {
			ct := parseTimestamp(completedAt.String)
			t.CompletedAt = &ct
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
