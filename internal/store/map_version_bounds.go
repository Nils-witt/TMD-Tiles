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

// MapVersionBounds is the real-world extent of a map version's tile pyramid,
// stored in map_versions.bounds so it is computed once (from the extracted
// tiles, at upload or sync time) instead of by rescanning disk on every
// request. MinZoom is the lowest zoom level with tiles, which is also the
// level the bounding box was derived from; MaxZoom is the highest. Its field
// set matches tilearchive.Bounds, so a computed value converts directly.
//
// It's stored as a single nullable jsonb column rather than six nullable
// scalar columns: the fields are only ever read and written together, and a
// NULL cleanly means "not computed yet" (a version stored before bounds were
// recorded, or one without any tiles).
type MapVersionBounds struct {
	MinZoom int     `json:"minZoom"`
	MaxZoom int     `json:"maxZoom"`
	West    float64 `json:"west"`
	South   float64 `json:"south"`
	East    float64 `json:"east"`
	North   float64 `json:"north"`
}

// Value implements driver.Valuer, storing the bounds as JSON.
func (b MapVersionBounds) Value() (driver.Value, error) {
	data, err := json.Marshal(b)
	if err != nil {
		return nil, fmt.Errorf("marshal map version bounds: %w", err)
	}

	return string(data), nil
}

// Scan implements sql.Scanner. A NULL column never reaches Scan when the
// destination is a *MapVersionBounds field: GORM and database/sql leave the
// pointer nil instead.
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

// GetMapVersionBounds returns the stored bounds of one map version, or nil
// if they haven't been computed yet. It returns ErrMapVersionNotFound if the
// map has no such version.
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

// SetMapVersionBounds stores the bounds of one map version, overwriting any
// previous value. Used to backfill versions recorded before bounds were
// stored; new versions get theirs at insert time (IncrementMapVersion,
// RecordSyncedMapVersion). It returns ErrMapVersionNotFound if the map has
// no such version.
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

// ListMapVersionsWithoutBounds returns every map version whose bounds
// haven't been computed yet, for the startup backfill.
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
