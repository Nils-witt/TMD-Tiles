package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MaxGeoObjectGroupNameRunes is the longest name a geo object group may have.
const MaxGeoObjectGroupNameRunes = 64

var (
	// ErrGeoObjectGroupNotFound reports a missing geo object group.
	ErrGeoObjectGroupNotFound = errors.New("geo object group not found")
	// ErrGeoObjectGroupColorInvalid reports a color that isn't "#rrggbb".
	ErrGeoObjectGroupColorInvalid = errors.New("group color must be #rrggbb")
	// ErrGeoObjectGroupInvalid reports a map or version that doesn't exist.
	ErrGeoObjectGroupInvalid = errors.New("map or version does not exist")
)

// GeoObjectGroupInfo describes one geo object group of a map version.
type GeoObjectGroupInfo struct {
	Name string `json:"name" db:"name"`
	// Color is nil when the client picks one.
	Color     *string   `json:"color" db:"color"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	UpdatedBy string    `json:"updatedBy" db:"updated_by"`
}

// ValidGeoObjectGroupName applies ValidLayerName's rules: groups are also URL
// path segments, and their name is their identity.
func ValidGeoObjectGroupName(name string) bool {
	return validEntityName(name, MaxGeoObjectGroupNameRunes)
}

// NormalizeGeoObjectGroupColor lower-cases a "#rrggbb" color, or returns
// ErrGeoObjectGroupColorInvalid.
func NormalizeGeoObjectGroupColor(color string) (string, error) {
	if !layerColorPattern.MatchString(color) {
		return "", ErrGeoObjectGroupColorInvalid
	}

	return strings.ToLower(color), nil
}

const geoObjectGroupInfoColumns = "name, color, created_at, updated_at, created_by, updated_by"

// ListGeoObjectGroups returns the groups of mapID's version ordered by name.
func (s *Store) ListGeoObjectGroups(ctx context.Context, mapID uuid.UUID, version string) ([]GeoObjectGroupInfo, error) {
	groups, err := queryAll[GeoObjectGroupInfo](ctx, s.db, `
		SELECT `+geoObjectGroupInfoColumns+` FROM geo_object_groups
		WHERE map_uuid = $1 AND version = $2
		ORDER BY name ASC
	`, mapID, version)
	if err != nil {
		return nil, fmt.Errorf("list geo object groups: %w", err)
	}

	return groups, nil
}

// SetGeoObjectGroup creates the group or updates its color. A nil color keeps
// an existing group's color. It returns ErrGeoObjectGroupInvalid for an unknown
// map version.
func (s *Store) SetGeoObjectGroup(ctx context.Context, mapID uuid.UUID, version, name string, color *string, actor string) (GeoObjectGroupInfo, error) {
	info, err := queryOne[GeoObjectGroupInfo](ctx, s.db, `
		INSERT INTO geo_object_groups (map_uuid, version, name, color, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET color = COALESCE(EXCLUDED.color, geo_object_groups.color),
			updated_at = now(), updated_by = EXCLUDED.updated_by
		RETURNING `+geoObjectGroupInfoColumns,
		mapID, version, name, color, actor)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return GeoObjectGroupInfo{}, ErrGeoObjectGroupInvalid
		}

		return GeoObjectGroupInfo{}, fmt.Errorf("set geo object group: %w", err)
	}

	return info, nil
}

// SetGeoObjectGroupColor records the change as an update, so a sync notices it.
// color must come from NormalizeGeoObjectGroupColor; nil removes it.
func (s *Store) SetGeoObjectGroupColor(ctx context.Context, mapID uuid.UUID, version, name string, color *string, actor string) (GeoObjectGroupInfo, error) {
	info, err := queryOne[GeoObjectGroupInfo](ctx, s.db, `
		UPDATE geo_object_groups
		SET color = $4, updated_at = now(), updated_by = $5
		WHERE map_uuid = $1 AND version = $2 AND name = $3
		RETURNING `+geoObjectGroupInfoColumns,
		mapID, version, name, color, actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return GeoObjectGroupInfo{}, ErrGeoObjectGroupNotFound
	}

	if err != nil {
		return GeoObjectGroupInfo{}, fmt.Errorf("set geo object group color: %w", err)
	}

	return info, nil
}

// DeleteGeoObjectGroup ungroups its geo objects without deleting them.
func (s *Store) DeleteGeoObjectGroup(ctx context.Context, mapID uuid.UUID, version, name string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM geo_object_groups WHERE map_uuid = $1 AND version = $2 AND name = $3`, mapID, version, name)
	if err != nil {
		return fmt.Errorf("delete geo object group: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrGeoObjectGroupNotFound
	}

	return nil
}

// UpsertSyncedGeoObjectGroup keeps the remote's timestamps and authors
// verbatim. It returns ErrGeoObjectGroupInvalid if the version isn't recorded
// locally.
func (s *Store) UpsertSyncedGeoObjectGroup(ctx context.Context, mapID uuid.UUID, version string, g GeoObjectGroupInfo) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO geo_object_groups (map_uuid, version, name, color, created_at, updated_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET color = EXCLUDED.color, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by
	`, mapID, version, g.Name, g.Color, g.CreatedAt, g.UpdatedAt, g.CreatedBy, g.UpdatedBy)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return ErrGeoObjectGroupInvalid
		}

		return fmt.Errorf("upsert synced geo object group: %w", err)
	}

	return nil
}
