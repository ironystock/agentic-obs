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

// ScenePreset stores a named source-visibility snapshot for a scene on an OBS instance.
type ScenePreset struct {
	ID        int64         `json:"id"`
	Instance  string        `json:"instance"`
	Name      string        `json:"name"`
	SceneName string        `json:"scene_name"`
	Sources   []SourceState `json:"sources,omitempty"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// SourceState captures visibility and optional settings for a source in a preset.
type SourceState struct {
	Name     string         `json:"name"`
	Visible  bool           `json:"visible"`
	Settings map[string]any `json:"settings,omitempty"`
}

// CreateScenePreset persists a new scene preset.
func (db *DB) CreateScenePreset(ctx context.Context, preset ScenePreset) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	preset.Instance = defaultInstance(preset.Instance)
	sourcesJSON, err := json.Marshal(preset.Sources)
	if err != nil {
		return 0, fmt.Errorf("marshal preset sources: %w", err)
	}

	res, err := db.conn.ExecContext(ctx, `
		INSERT INTO scene_presets (instance, name, scene_name, sources, created_at, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, preset.Instance, preset.Name, preset.SceneName, string(sourcesJSON))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return 0, fmt.Errorf("preset %q already exists on instance %q", preset.Name, preset.Instance)
		}
		return 0, fmt.Errorf("insert preset: %w", err)
	}
	return res.LastInsertId()
}

// GetScenePreset loads a preset by instance and name.
func (db *DB) GetScenePreset(ctx context.Context, instance, name string) (*ScenePreset, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	instance = defaultInstance(instance)
	var p ScenePreset
	var sourcesJSON, createdAt, updatedAt string
	err := db.conn.QueryRowContext(ctx, `
		SELECT id, instance, name, scene_name, sources, created_at, updated_at
		FROM scene_presets WHERE instance = ? AND name = ?
	`, instance, name).Scan(&p.ID, &p.Instance, &p.Name, &p.SceneName, &sourcesJSON, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("preset %q not found on instance %q", name, instance)
	}
	if err != nil {
		return nil, fmt.Errorf("get preset: %w", err)
	}
	if sourcesJSON != "" {
		if err := json.Unmarshal([]byte(sourcesJSON), &p.Sources); err != nil {
			return nil, fmt.Errorf("unmarshal preset sources: %w", err)
		}
	}
	p.CreatedAt = parseTimestamp(createdAt)
	p.UpdatedAt = parseTimestamp(updatedAt)
	return &p, nil
}

// ListScenePresets returns presets optionally filtered by instance and/or sceneName.
func (db *DB) ListScenePresets(ctx context.Context, instance, sceneName string) ([]*ScenePreset, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	var query strings.Builder
	var args []any
	query.WriteString(`SELECT id, instance, name, scene_name, sources, created_at, updated_at FROM scene_presets WHERE 1=1`)
	if instance != "" {
		query.WriteString(` AND instance = ?`)
		args = append(args, instance)
	}
	if sceneName != "" {
		query.WriteString(` AND scene_name = ?`)
		args = append(args, sceneName)
	}
	query.WriteString(` ORDER BY created_at DESC, id DESC`)

	rows, err := db.conn.QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("list presets: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*ScenePreset
	for rows.Next() {
		var p ScenePreset
		var sourcesJSON, createdAt, updatedAt string
		if err := rows.Scan(&p.ID, &p.Instance, &p.Name, &p.SceneName, &sourcesJSON, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan preset: %w", err)
		}
		if sourcesJSON != "" {
			_ = json.Unmarshal([]byte(sourcesJSON), &p.Sources)
		}
		p.CreatedAt = parseTimestamp(createdAt)
		p.UpdatedAt = parseTimestamp(updatedAt)
		out = append(out, &p)
	}
	return out, rows.Err()
}

// RenameScenePreset renames a preset on an instance.
func (db *DB) RenameScenePreset(ctx context.Context, instance, oldName, newName string) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	instance = defaultInstance(instance)
	res, err := db.conn.ExecContext(ctx, `
		UPDATE scene_presets SET name = ?, updated_at = CURRENT_TIMESTAMP
		WHERE instance = ? AND name = ?
	`, newName, instance, oldName)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return fmt.Errorf("preset %q already exists on instance %q", newName, instance)
		}
		return fmt.Errorf("rename preset: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("preset %q not found on instance %q", oldName, instance)
	}
	return nil
}

// DeleteScenePreset deletes a preset by instance and name.
func (db *DB) DeleteScenePreset(ctx context.Context, instance, name string) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	instance = defaultInstance(instance)
	res, err := db.conn.ExecContext(ctx, `DELETE FROM scene_presets WHERE instance = ? AND name = ?`, instance, name)
	if err != nil {
		return fmt.Errorf("delete preset: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("preset %q not found on instance %q", name, instance)
	}
	return nil
}
