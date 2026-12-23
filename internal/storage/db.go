// Package storage provides pure-Go SQLite persistence for runtime state
// (presets, binary-BLOB screenshots, automation rules/executions, action history, and MCP tasks).
package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// DB manages the SQLite connection pool and runtime repositories.
type DB struct {
	conn *sql.DB
	mu   sync.RWMutex
}

// Options configures opening the runtime SQLite database.
type Options struct {
	Path string
}

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		name:    "v2_initial_runtime_schema",
		sql: `
CREATE TABLE scene_presets (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	instance TEXT NOT NULL DEFAULT 'default',
	name TEXT NOT NULL,
	scene_name TEXT NOT NULL,
	sources TEXT NOT NULL DEFAULT '[]',
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE(instance, name)
);
CREATE INDEX idx_scene_presets_instance_scene ON scene_presets(instance, scene_name);

CREATE TABLE screenshot_sources (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	instance TEXT NOT NULL DEFAULT 'default',
	name TEXT NOT NULL,
	source_name TEXT NOT NULL,
	cadence_ms INTEGER NOT NULL DEFAULT 5000,
	image_format TEXT NOT NULL DEFAULT 'png',
	image_width INTEGER NOT NULL DEFAULT 0,
	image_height INTEGER NOT NULL DEFAULT 0,
	quality INTEGER NOT NULL DEFAULT 80,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE(instance, name)
);

CREATE TABLE screenshots (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	source_id INTEGER NOT NULL,
	image_data BLOB NOT NULL,
	mime_type TEXT NOT NULL,
	size_bytes INTEGER NOT NULL,
	captured_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	FOREIGN KEY (source_id) REFERENCES screenshot_sources(id) ON DELETE CASCADE
);
CREATE INDEX idx_screenshots_source_captured ON screenshots(source_id, captured_at DESC, id DESC);

CREATE TABLE action_history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	instance TEXT NOT NULL DEFAULT 'default',
	action TEXT NOT NULL,
	tool_name TEXT NOT NULL DEFAULT '',
	input TEXT NOT NULL DEFAULT '',
	output TEXT NOT NULL DEFAULT '',
	success INTEGER NOT NULL DEFAULT 1,
	duration_ms INTEGER NOT NULL DEFAULT 0,
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_action_history_created ON action_history(created_at DESC);
CREATE INDEX idx_action_history_tool ON action_history(tool_name);

CREATE TABLE automation_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	instance TEXT NOT NULL DEFAULT 'default',
	name TEXT UNIQUE NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	enabled INTEGER NOT NULL DEFAULT 1,
	trigger_type TEXT NOT NULL,
	trigger_config TEXT NOT NULL DEFAULT '{}',
	actions TEXT NOT NULL DEFAULT '[]',
	cooldown_ms INTEGER NOT NULL DEFAULT 0,
	priority INTEGER NOT NULL DEFAULT 0,
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	last_run TIMESTAMP,
	run_count INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_automation_rules_enabled ON automation_rules(enabled);
CREATE INDEX idx_automation_rules_trigger ON automation_rules(trigger_type);

CREATE TABLE rule_executions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	rule_id INTEGER NOT NULL,
	rule_name TEXT NOT NULL,
	instance TEXT NOT NULL DEFAULT 'default',
	trigger_type TEXT NOT NULL,
	trigger_data TEXT NOT NULL DEFAULT '{}',
	started_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	completed_at TIMESTAMP,
	status TEXT NOT NULL,
	action_results TEXT NOT NULL DEFAULT '[]',
	error TEXT NOT NULL DEFAULT '',
	duration_ms INTEGER NOT NULL DEFAULT 0,
	FOREIGN KEY (rule_id) REFERENCES automation_rules(id) ON DELETE CASCADE
);
CREATE INDEX idx_rule_executions_rule_started ON rule_executions(rule_id, started_at DESC);

CREATE TABLE mcp_tasks (
	id TEXT PRIMARY KEY,
	kind TEXT NOT NULL,
	instance TEXT NOT NULL DEFAULT 'default',
	status TEXT NOT NULL,
	progress REAL NOT NULL DEFAULT 0,
	message TEXT NOT NULL DEFAULT '',
	input_json TEXT NOT NULL DEFAULT '{}',
	result_json TEXT NOT NULL DEFAULT '',
	error TEXT NOT NULL DEFAULT '',
	ttl_seconds INTEGER NOT NULL DEFAULT 3600,
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	completed_at TIMESTAMP
);
CREATE INDEX idx_mcp_tasks_status_updated ON mcp_tasks(status, updated_at DESC);
`,
	},
}

// Open initializes the SQLite runtime database with WAL, busy_timeout,
// restrictive permissions, and versioned forward migrations.
func Open(ctx context.Context, opts Options) (*DB, error) {
	if opts.Path == "" {
		return nil, fmt.Errorf("database path cannot be empty")
	}

	isMemory := opts.Path == ":memory:"
	if !isMemory {
		dir := filepath.Dir(opts.Path)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create database directory %s: %w", dir, err)
		}
	}

	dsn := opts.Path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)"
	if isMemory {
		dsn = "file::memory:?cache=shared&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	}

	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", opts.Path, err)
	}

	// Single writer serialized or small bounded pool with busy_timeout.
	if isMemory {
		conn.SetMaxOpenConns(1)
	} else {
		conn.SetMaxOpenConns(4)
		conn.SetMaxIdleConns(2)
	}

	if err := conn.PingContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	if !isMemory {
		_ = os.Chmod(opts.Path, 0o600)
	}

	db := &DB{conn: conn}
	if err := db.migrate(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}
	return db, nil
}

func (db *DB) migrate(ctx context.Context) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if _, err := db.conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	var current int
	if err := db.conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("read current schema version: %w", err)
	}

	for _, m := range migrations {
		if m.version <= current {
			continue
		}
		tx, err := db.conn.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name) VALUES (?, ?)`, m.version, m.name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}
	return nil
}

// SchemaVersion returns the latest applied schema migration version.
func (db *DB) SchemaVersion(ctx context.Context) (int, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	var v int
	err := db.conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v)
	return v, err
}

// Ping verifies database connectivity.
func (db *DB) Ping(ctx context.Context) error {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.conn == nil {
		return fmt.Errorf("database closed")
	}
	return db.conn.PingContext(ctx)
}

// Close closes the underlying SQLite connection pool.
func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.conn == nil {
		return nil
	}
	err := db.conn.Close()
	db.conn = nil
	return err
}

func defaultInstance(inst string) string {
	if inst == "" {
		return "default"
	}
	return inst
}

func parseTimestamp(s string) time.Time {
	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		time.DateTime,
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
