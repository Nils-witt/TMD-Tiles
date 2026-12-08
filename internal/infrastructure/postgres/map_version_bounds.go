package postgres

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MapVersionBounds is a version's tile extent, computed once at upload or sync
// time instead of rescanning disk on every request. The bounding box is derived
// from MaxZoom. Its fields match tilearchive.Bounds, so a computed value
// converts directly.
//
// It's one nullable jsonb column since the fields are only used together, and
// NULL means "not computed yet".
type MapVersionBounds struct {
	MinZoom int     `json:"minZoom"`
	MaxZoom int     `json:"maxZoom"`
	West    float64 `json:"west"`
	South   float64 `json:"south"`
	East    float64 `json:"east"`
	North   float64 `json:"north"`
}

// Value stores the bounds as JSON.
func (b MapVersionBounds) Value() (driver.Value, error) {
	data, err := json.Marshal(b)
	if err != nil {
		return nil, fmt.Errorf("marshal map version bounds: %w", err)
	}

	return string(data), nil
}

// Scan never sees NULL for a *MapVersionBounds field: the pointer stays nil
// instead.
func (b *MapVersionBounds) Scan(src any) error {
	switch v := src.(type) {
	case []byte:
		return json.Unmarshal(v, b)
	case string:
		return json.Unmarshal([]byte(v), b)
	default:
		return fmt.Errorf("scan map version bounds: unsupported type %T", src)
	}
}

// GetMapVersionBounds returns nil bounds if they haven't been computed, or
// ErrMapVersionNotFound.
func (s *Store) GetMapVersionBounds(ctx context.Context, id uuid.UUID, version string) (*MapVersionBounds, error) {
	var bounds *MapVersionBounds

	err := s.db.QueryRow(ctx, `SELECT bounds FROM map_versions WHERE map_uuid = $1 AND version = $2`, id, version).Scan(&bounds)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMapVersionNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get map version bounds: %w", err)
	}

	return bounds, nil
}

// SetMapVersionBounds backfills versions recorded before bounds were stored. It
// returns ErrMapVersionNotFound.
func (s *Store) SetMapVersionBounds(ctx context.Context, id uuid.UUID, version string, bounds MapVersionBounds) error {
	tag, err := s.db.Exec(ctx, `UPDATE map_versions SET bounds = $3 WHERE map_uuid = $1 AND version = $2`, id, version, bounds)
	if err != nil {
		return fmt.Errorf("set map version bounds: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrMapVersionNotFound
	}

	return nil
}

// MapVersionRef identifies one map version.
type MapVersionRef struct {
	MapUUID uuid.UUID `db:"map_uuid"`
	Version string    `db:"version"`
}

// ListMapVersionsWithoutBounds feeds the startup backfill.
func (s *Store) ListMapVersionsWithoutBounds(ctx context.Context) ([]MapVersionRef, error) {
	refs, err := queryAll[MapVersionRef](ctx, s.db, `
		SELECT map_uuid, version FROM map_versions WHERE bounds IS NULL ORDER BY map_uuid, version
	`)
	if err != nil {
		return nil, fmt.Errorf("list map versions without bounds: %w", err)
	}

	return refs, nil
}
