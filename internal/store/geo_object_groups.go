package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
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

// Deleting a version drops its groups through the foreign key Migrate adds (see
// foreignKeys).
type geoObjectGroupModel struct {
	MapUUID   uuid.UUID `gorm:"column:map_uuid;type:uuid;primaryKey"`
	Version   string    `gorm:"column:version;primaryKey"`
	Name      string    `gorm:"column:name;primaryKey"`
	Color     *string   `gorm:"column:color"`
	CreatedAt time.Time `gorm:"column:created_at;not null;default:now()"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null;default:now()"`
	CreatedBy string    `gorm:"column:created_by;not null"`
	UpdatedBy string    `gorm:"column:updated_by;not null"`
}

func (geoObjectGroupModel) TableName() string { return "geo_object_groups" }

// GeoObjectGroupInfo describes one geo object group of a map version.
type GeoObjectGroupInfo struct {
	Name string `json:"name"`
	// Color is nil when the client picks one.
	Color     *string   `json:"color"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy string    `json:"createdBy"`
	UpdatedBy string    `json:"updatedBy"`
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
	groups := []GeoObjectGroupInfo{}

	err := s.db.WithContext(ctx).Table("geo_object_groups").
		Select(geoObjectGroupInfoColumns).
		Where("map_uuid = ? AND version = ?", mapID, version).
		Order("name ASC").
		Find(&groups).Error
	if err != nil {
		return nil, fmt.Errorf("list geo object groups: %w", err)
	}

	return groups, nil
}

// SetGeoObjectGroup creates the group or updates its color. A nil color keeps
// an existing group's color. It returns ErrGeoObjectGroupInvalid for an unknown
// map version.
func (s *Store) SetGeoObjectGroup(ctx context.Context, mapID uuid.UUID, version, name string, color *string, actor string) (GeoObjectGroupInfo, error) {
	var info GeoObjectGroupInfo

	err := s.db.WithContext(ctx).Raw(`
		INSERT INTO geo_object_groups (map_uuid, version, name, color, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET color = COALESCE(EXCLUDED.color, geo_object_groups.color),
			updated_at = now(), updated_by = EXCLUDED.updated_by
		RETURNING `+geoObjectGroupInfoColumns,
		mapID, version, name, color, actor, actor).Scan(&info).Error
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
	var info GeoObjectGroupInfo

	res := s.db.WithContext(ctx).Raw(`
		UPDATE geo_object_groups
		SET color = ?, updated_at = now(), updated_by = ?
		WHERE map_uuid = ? AND version = ? AND name = ?
		RETURNING `+geoObjectGroupInfoColumns,
		color, actor, mapID, version, name).Scan(&info)
	if res.Error != nil {
		return GeoObjectGroupInfo{}, fmt.Errorf("set geo object group color: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return GeoObjectGroupInfo{}, ErrGeoObjectGroupNotFound
	}

	return info, nil
}

// DeleteGeoObjectGroup ungroups its geo objects without deleting them.
func (s *Store) DeleteGeoObjectGroup(ctx context.Context, mapID uuid.UUID, version, name string) error {
	res := s.db.WithContext(ctx).Exec(`DELETE FROM geo_object_groups WHERE map_uuid = ? AND version = ? AND name = ?`, mapID, version, name)
	if res.Error != nil {
		return fmt.Errorf("delete geo object group: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrGeoObjectGroupNotFound
	}

	return nil
}

// UpsertSyncedGeoObjectGroup keeps the remote's timestamps and authors
// verbatim. It returns ErrGeoObjectGroupInvalid if the version isn't recorded
// locally.
func (s *Store) UpsertSyncedGeoObjectGroup(ctx context.Context, mapID uuid.UUID, version string, g GeoObjectGroupInfo) error {
	err := s.db.WithContext(ctx).Exec(`
		INSERT INTO geo_object_groups (map_uuid, version, name, color, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET color = EXCLUDED.color, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by
	`, mapID, version, g.Name, g.Color, g.CreatedAt, g.UpdatedAt, g.CreatedBy, g.UpdatedBy).Error
	if err != nil {
		if isPgErrCode(err, "23503") {
			return ErrGeoObjectGroupInvalid
		}

		return fmt.Errorf("upsert synced geo object group: %w", err)
	}

	return nil
}
