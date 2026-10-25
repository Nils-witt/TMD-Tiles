package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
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

	err := s.db.WithContext(ctx).
		Raw(`SELECT bounds FROM map_versions WHERE map_uuid = ? AND version = ?`, id, version).
		Row().Scan(&bounds)
	if errors.Is(err, sql.ErrNoRows) {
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
	res := s.db.WithContext(ctx).
		Exec(`UPDATE map_versions SET bounds = ? WHERE map_uuid = ? AND version = ?`, bounds, id, version)
	if res.Error != nil {
		return fmt.Errorf("set map version bounds: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrMapVersionNotFound
	}

	return nil
}

// MapVersionRef identifies one map version.
type MapVersionRef struct {
	MapUUID uuid.UUID
	Version string
}

// ListMapVersionsWithoutBounds feeds the startup backfill.
func (s *Store) ListMapVersionsWithoutBounds(ctx context.Context) ([]MapVersionRef, error) {
	var refs []MapVersionRef

	err := s.db.WithContext(ctx).Table("map_versions").
		Select("map_uuid, version").
		Where("bounds IS NULL").
		Order("map_uuid, version").
		Scan(&refs).Error
	if err != nil {
		return nil, fmt.Errorf("list map versions without bounds: %w", err)
	}

	return refs, nil
}
