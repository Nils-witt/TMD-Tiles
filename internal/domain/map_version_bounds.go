package domain

import (
	"database/sql/driver"
	"encoding/json"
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

// MapVersionRef identifies one map version.
type MapVersionRef struct {
	MapUUID uuid.UUID `db:"map_uuid"`
	Version string    `db:"version"`
}
