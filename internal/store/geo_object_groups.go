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
	// ErrGeoObjectGroupNotFound is returned when a geo object group lookup finds no matching row.
	ErrGeoObjectGroupNotFound = errors.New("geo object group not found")
	// ErrGeoObjectGroupColorInvalid is returned when a group color isn't "#rrggbb".
	ErrGeoObjectGroupColorInvalid = errors.New("group color must be #rrggbb")
	// ErrGeoObjectGroupInvalid is returned when saving a geo object group references a map or version that does not exist.
	ErrGeoObjectGroupInvalid = errors.New("map or version does not exist")
)

// geoObjectGroupModel is the GORM-mapped form of one row in
// geo_object_groups: a named group geo objects of a specific map version may
// belong to, without any data of its own beyond a name and an optional
// color. The composite (map_uuid, version) foreign key to map_versions is
// added by Migrate (see foreignKeys), so deleting a version drops its
// groups.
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

// TableName implements the gorm.Tabler interface.
func (geoObjectGroupModel) TableName() string { return "geo_object_groups" }

// GeoObjectGroupInfo describes one geo object group of a map version.
type GeoObjectGroupInfo struct {
	Name string `json:"name"`
	// Color is the "#rrggbb" color geo objects of this group are drawn in,
	// or nil when the group has none picked and the client chooses one.
	Color     *string   `json:"color"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy string    `json:"createdBy"`
	UpdatedBy string    `json:"updatedBy"`
}

// ValidGeoObjectGroupName reports whether name is usable as a geo object
// group name — the same rules as ValidLayerName (see its doc comment):
// groups are also referenced as URL path segments, and their name is their
// identity (there is no rename; deleting and recreating one under a new name
// is the way, same as for layers).
func ValidGeoObjectGroupName(name string) bool {
	return validEntityName(name, MaxGeoObjectGroupNameRunes)
}

// NormalizeGeoObjectGroupColor returns color in its stored form (lower-case
// "#rrggbb"), or ErrGeoObjectGroupColorInvalid if it isn't a color of that
// form.
func NormalizeGeoObjectGroupColor(color string) (string, error) {
	if !layerColorPattern.MatchString(color) {
		return "", ErrGeoObjectGroupColorInvalid
	}

	return strings.ToLower(color), nil
}

const geoObjectGroupInfoColumns = "name, color, created_at, updated_at, created_by, updated_by"

// ListGeoObjectGroups returns the geo object groups of mapID's version
// ordered by name. A version without groups (or an unknown one) yields an
// empty list.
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

// SetGeoObjectGroup creates the group name on mapID's version, or updates its
// color if it already exists (keeping its creation time and author). A
// non-nil color (see NormalizeGeoObjectGroupColor) is stored with the group;
// nil keeps the color of an existing group and leaves a new one without one.
// It returns ErrGeoObjectGroupInvalid if that map/version combination
// doesn't exist in map_versions.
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

// SetGeoObjectGroupColor changes the color of an existing group (nil removes
// it) and records the change as an update, so a sync notices it. color must
// come from NormalizeGeoObjectGroupColor. It returns ErrGeoObjectGroupNotFound
// if the group doesn't exist.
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

// DeleteGeoObjectGroup removes one group. Its geo objects are not deleted,
// only ungrouped: geo_object_group_members rows for it go with it (ON DELETE
// CASCADE, see foreignKeys), but geo_objects itself is untouched. It returns
// ErrGeoObjectGroupNotFound if it doesn't exist.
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

// UpsertSyncedGeoObjectGroup creates or overwrites a locally-mirrored geo
// object group, preserving the remote's CreatedAt/UpdatedAt/CreatedBy/
// UpdatedBy verbatim (mirroring UpsertSyncedMapLayer) rather than resetting
// them to now()/the sync actor. It returns ErrGeoObjectGroupInvalid if the
// version hasn't been recorded locally.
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
