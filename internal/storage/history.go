package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// ActionRecord tracks an audited MCP or Web UI tool invocation.
type ActionRecord struct {
	ID         int64     `json:"id"`
	Instance   string    `json:"instance"`
	Action     string    `json:"action"`
	ToolName   string    `json:"tool_name,omitempty"`
	Input      string    `json:"input,omitempty"`
	Output     string    `json:"output,omitempty"`
	Success    bool      `json:"success"`
	DurationMs int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at"`
}

// ActionStats aggregates audit history metrics.
type ActionStats struct {
	TotalActions      int64           `json:"total_actions"`
	SuccessfulActions int64           `json:"successful_actions"`
	FailedActions     int64           `json:"failed_actions"`
	AvgDurationMs     float64         `json:"avg_duration_ms"`
	TopTools          []ToolCountStat `json:"top_tools"`
}

// ToolCountStat holds invocation frequency for a single tool.
type ToolCountStat struct {
	ToolName string `json:"tool_name"`
	Count    int64  `json:"count"`
}

// RecordAction writes an audit entry into action_history.
func (db *DB) RecordAction(ctx context.Context, rec ActionRecord) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	rec.Instance = defaultInstance(rec.Instance)
	success := 0
	if rec.Success {
		success = 1
	}

	res, err := db.conn.ExecContext(ctx, `
		INSERT INTO action_history (instance, action, tool_name, input, output, success, duration_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
	`, rec.Instance, rec.Action, rec.ToolName, rec.Input, rec.Output, success, rec.DurationMs)
	if err != nil {
		return 0, fmt.Errorf("record action: %w", err)
	}
	return res.LastInsertId()
}

// ListRecentActions returns recent action records optionally filtered by toolName.
func (db *DB) ListRecentActions(ctx context.Context, toolName string, limit int) ([]ActionRecord, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if limit <= 0 || limit > 500 {
		limit = 100
	}

	var rows *sql.Rows
	var err error
	if toolName != "" {
		rows, err = db.conn.QueryContext(ctx, `
			SELECT id, instance, action, tool_name, input, output, success, duration_ms, created_at
			FROM action_history WHERE tool_name = ?
			ORDER BY created_at DESC, id DESC LIMIT ?
		`, toolName, limit)
	} else {
		rows, err = db.conn.QueryContext(ctx, `
			SELECT id, instance, action, tool_name, input, output, success, duration_ms, created_at
			FROM action_history ORDER BY created_at DESC, id DESC LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list actions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]ActionRecord, 0)
	for rows.Next() {
		var r ActionRecord
		var success int
		var createdAt string
		if err := rows.Scan(&r.ID, &r.Instance, &r.Action, &r.ToolName, &r.Input, &r.Output, &success, &r.DurationMs, &createdAt); err != nil {
			return nil, fmt.Errorf("scan action: %w", err)
		}
		r.Success = success == 1
		r.CreatedAt = parseTimestamp(createdAt)
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetActionStats computes summary statistics over action_history.
func (db *DB) GetActionStats(ctx context.Context) (*ActionStats, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	stats := &ActionStats{TopTools: []ToolCountStat{}}
	var avg sql.NullFloat64
	if err := db.conn.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN success = 1 THEN 1 ELSE 0 END), 0),
			AVG(CASE WHEN duration_ms > 0 THEN duration_ms END)
		FROM action_history
	`).Scan(&stats.TotalActions, &stats.SuccessfulActions, &avg); err != nil {
		return nil, fmt.Errorf("query action stats: %w", err)
	}
	stats.FailedActions = stats.TotalActions - stats.SuccessfulActions
	if avg.Valid {
		stats.AvgDurationMs = avg.Float64
	}

	rows, err := db.conn.QueryContext(ctx, `
		SELECT tool_name, COUNT(*) AS cnt
		FROM action_history WHERE tool_name != ''
		GROUP BY tool_name ORDER BY cnt DESC LIMIT 10
	`)
	if err != nil {
		return nil, fmt.Errorf("query top tools: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item ToolCountStat
		if err := rows.Scan(&item.ToolName, &item.Count); err == nil {
			stats.TopTools = append(stats.TopTools, item)
		}
	}
	return stats, rows.Err()
}

// ClearOldActions removes action history entries older than olderThan.
func (db *DB) ClearOldActions(ctx context.Context, olderThan time.Duration) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	cutoff := time.Now().UTC().Add(-olderThan).Format(time.DateTime)
	res, err := db.conn.ExecContext(ctx, `DELETE FROM action_history WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("clear old actions: %w", err)
	}
	return res.RowsAffected()
}
