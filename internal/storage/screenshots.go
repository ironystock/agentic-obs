package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ScreenshotSource defines a periodic visual monitoring capture target.
type ScreenshotSource struct {
	ID          int64     `json:"id"`
	Instance    string    `json:"instance"`
	Name        string    `json:"name"`
	SourceName  string    `json:"source_name"`
	CadenceMs   int       `json:"cadence_ms"`
	ImageFormat string    `json:"image_format"` // png, jpg, webp
	ImageWidth  int       `json:"image_width"`
	ImageHeight int       `json:"image_height"`
	Quality     int       `json:"quality"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Screenshot holds raw binary image bytes (not base64) for a captured frame.
type Screenshot struct {
	ID         int64     `json:"id"`
	SourceID   int64     `json:"source_id"`
	ImageData  []byte    `json:"-"`
	MimeType   string    `json:"mime_type"`
	SizeBytes  int       `json:"size_bytes"`
	CapturedAt time.Time `json:"captured_at"`
}

// CreateScreenshotSource creates a new screenshot monitoring source.
func (db *DB) CreateScreenshotSource(ctx context.Context, src ScreenshotSource) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	src.Instance = defaultInstance(src.Instance)
	if src.CadenceMs <= 0 {
		src.CadenceMs = 5000
	}
	if src.ImageFormat == "" {
		src.ImageFormat = "png"
	}
	if src.Quality <= 0 {
		src.Quality = 80
	}

	enabled := 0
	if src.Enabled {
		enabled = 1
	}

	res, err := db.conn.ExecContext(ctx, `
		INSERT INTO screenshot_sources
			(instance, name, source_name, cadence_ms, image_format, image_width, image_height, quality, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, src.Instance, src.Name, src.SourceName, src.CadenceMs, src.ImageFormat, src.ImageWidth, src.ImageHeight, src.Quality, enabled)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return 0, fmt.Errorf("screenshot source %q already exists on instance %q", src.Name, src.Instance)
		}
		return 0, fmt.Errorf("create screenshot source: %w", err)
	}
	return res.LastInsertId()
}

// GetScreenshotSourceByName loads a screenshot source by instance and name.
func (db *DB) GetScreenshotSourceByName(ctx context.Context, instance, name string) (*ScreenshotSource, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	instance = defaultInstance(instance)
	var s ScreenshotSource
	var enabled int
	var createdAt, updatedAt string
	err := db.conn.QueryRowContext(ctx, `
		SELECT id, instance, name, source_name, cadence_ms, image_format, image_width, image_height, quality, enabled, created_at, updated_at
		FROM screenshot_sources WHERE instance = ? AND name = ?
	`, instance, name).Scan(&s.ID, &s.Instance, &s.Name, &s.SourceName, &s.CadenceMs, &s.ImageFormat, &s.ImageWidth, &s.ImageHeight, &s.Quality, &enabled, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("screenshot source %q not found on instance %q", name, instance)
	}
	if err != nil {
		return nil, fmt.Errorf("get screenshot source: %w", err)
	}
	s.Enabled = enabled == 1
	s.CreatedAt = parseTimestamp(createdAt)
	s.UpdatedAt = parseTimestamp(updatedAt)
	return &s, nil
}

// ListScreenshotSources returns screenshot sources optionally filtered by instance.
func (db *DB) ListScreenshotSources(ctx context.Context, instance string) ([]*ScreenshotSource, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	var rows *sql.Rows
	var err error
	if instance != "" {
		rows, err = db.conn.QueryContext(ctx, `
			SELECT id, instance, name, source_name, cadence_ms, image_format, image_width, image_height, quality, enabled, created_at, updated_at
			FROM screenshot_sources WHERE instance = ? ORDER BY created_at DESC, id DESC
		`, instance)
	} else {
		rows, err = db.conn.QueryContext(ctx, `
			SELECT id, instance, name, source_name, cadence_ms, image_format, image_width, image_height, quality, enabled, created_at, updated_at
			FROM screenshot_sources ORDER BY created_at DESC, id DESC
		`)
	}
	if err != nil {
		return nil, fmt.Errorf("list screenshot sources: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*ScreenshotSource
	for rows.Next() {
		var s ScreenshotSource
		var enabled int
		var createdAt, updatedAt string
		if err := rows.Scan(&s.ID, &s.Instance, &s.Name, &s.SourceName, &s.CadenceMs, &s.ImageFormat, &s.ImageWidth, &s.ImageHeight, &s.Quality, &enabled, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan screenshot source: %w", err)
		}
		s.Enabled = enabled == 1
		s.CreatedAt = parseTimestamp(createdAt)
		s.UpdatedAt = parseTimestamp(updatedAt)
		out = append(out, &s)
	}
	return out, rows.Err()
}

// UpdateScreenshotSource updates mutable fields of a screenshot source.
func (db *DB) UpdateScreenshotSource(ctx context.Context, src ScreenshotSource) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	enabled := 0
	if src.Enabled {
		enabled = 1
	}
	res, err := db.conn.ExecContext(ctx, `
		UPDATE screenshot_sources
		SET source_name = ?, cadence_ms = ?, image_format = ?, image_width = ?, image_height = ?, quality = ?, enabled = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, src.SourceName, src.CadenceMs, src.ImageFormat, src.ImageWidth, src.ImageHeight, src.Quality, enabled, src.ID)
	if err != nil {
		return fmt.Errorf("update screenshot source: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("screenshot source id %d not found", src.ID)
	}
	return nil
}

// DeleteScreenshotSource deletes a screenshot source and cascades its stored frames.
func (db *DB) DeleteScreenshotSource(ctx context.Context, id int64) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	res, err := db.conn.ExecContext(ctx, `DELETE FROM screenshot_sources WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete screenshot source: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("screenshot source id %d not found", id)
	}
	return nil
}

// SaveScreenshot stores raw binary image bytes.
func (db *DB) SaveScreenshot(ctx context.Context, shot Screenshot) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	size := shot.SizeBytes
	if size == 0 {
		size = len(shot.ImageData)
	}
	res, err := db.conn.ExecContext(ctx, `
		INSERT INTO screenshots (source_id, image_data, mime_type, size_bytes, captured_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
	`, shot.SourceID, shot.ImageData, shot.MimeType, size)
	if err != nil {
		return 0, fmt.Errorf("save screenshot: %w", err)
	}
	return res.LastInsertId()
}

// GetLatestScreenshot returns the most recent captured binary frame for a source.
func (db *DB) GetLatestScreenshot(ctx context.Context, sourceID int64) (*Screenshot, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	var s Screenshot
	var capturedAt string
	err := db.conn.QueryRowContext(ctx, `
		SELECT id, source_id, image_data, mime_type, size_bytes, captured_at
		FROM screenshots WHERE source_id = ?
		ORDER BY captured_at DESC, id DESC LIMIT 1
	`, sourceID).Scan(&s.ID, &s.SourceID, &s.ImageData, &s.MimeType, &s.SizeBytes, &capturedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("no screenshots found for source id %d", sourceID)
	}
	if err != nil {
		return nil, fmt.Errorf("get latest screenshot: %w", err)
	}
	s.CapturedAt = parseTimestamp(capturedAt)
	return &s, nil
}

// DeleteOldScreenshots prunes older frames beyond keepCount for a source.
func (db *DB) DeleteOldScreenshots(ctx context.Context, sourceID int64, keepCount int) (int64, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	res, err := db.conn.ExecContext(ctx, `
		DELETE FROM screenshots
		WHERE source_id = ? AND id NOT IN (
			SELECT id FROM screenshots
			WHERE source_id = ?
			ORDER BY captured_at DESC, id DESC
			LIMIT ?
		)
	`, sourceID, sourceID, keepCount)
	if err != nil {
		return 0, fmt.Errorf("prune screenshots: %w", err)
	}
	return res.RowsAffected()
}
