package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxLayerNameRunes is the longest name a map layer may have.
const MaxLayerNameRunes = 64

var (
	// ErrMapLayerNotFound is returned when a map layer lookup finds no matching row.
	ErrMapLayerNotFound = errors.New("map layer not found")
	// ErrMapLayerColorInvalid is returned when a layer color isn't "#rrggbb".
	ErrMapLayerColorInvalid = errors.New("layer color must be #rrggbb")
	// ErrMapLayerInvalid is returned when saving a map layer references a map or version that does not exist.
	ErrMapLayerInvalid = errors.New("map or version does not exist")
)

// mapLayerModel is the GORM-mapped form of one row in map_version_layers: a
// named GeoJSON document attached to a specific map version. The composite
// (map_uuid, version) foreign key to map_versions is added by Migrate (see
// foreignKeys), so deleting a version drops its layers.
type mapLayerModel struct {
	MapUUID   uuid.UUID `gorm:"column:map_uuid;type:uuid;primaryKey"`
	Version   string    `gorm:"column:version;primaryKey"`
	Name      string    `gorm:"column:name;primaryKey"`
	Data      []byte    `gorm:"column:data;type:jsonb;not null"`
	Color     *string   `gorm:"column:color"`
	CreatedAt time.Time `gorm:"column:created_at;not null;default:now()"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null;default:now()"`
	CreatedBy string    `gorm:"column:created_by;not null"`
	UpdatedBy string    `gorm:"column:updated_by;not null"`
}

// TableName implements the gorm.Tabler interface.
func (mapLayerModel) TableName() string { return "map_version_layers" }

// MapLayerInfo describes one GeoJSON layer of a map version, without its
// (potentially large) data.
type MapLayerInfo struct {
	Name string `json:"name"`
	// Color is the "#rrggbb" color the layer is drawn in, or nil when the
	// layer has none picked and the client chooses one.
	Color     *string   `json:"color"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy string    `json:"createdBy"`
	UpdatedBy string    `json:"updatedBy"`
}

// MapLayerRecord is a layer together with its GeoJSON document.
type MapLayerRecord struct {
	MapLayerInfo

	Data json.RawMessage `json:"-"`
}

// ValidLayerName reports whether name is usable as a layer name: 1 to
// MaxLayerNameRunes characters without surrounding whitespace, control
// characters or "/" (names are also URL path segments), and not "." or "..".
func ValidLayerName(name string) bool {
	return validEntityName(name, MaxLayerNameRunes)
}

// validEntityName is the shared rule behind ValidLayerName and
// ValidGeoObjectGroupName (see geo_object_groups.go): 1 to maxRunes
// characters without surrounding whitespace, control characters or "/"
// (both names are also used as URL path segments), and not "." or "..".
func validEntityName(name string, maxRunes int) bool {
	if name == "" || name == "." || name == ".." || name != strings.TrimSpace(name) {
		return false
	}

	if utf8.RuneCountInString(name) > maxRunes || !utf8.ValidString(name) {
		return false
	}

	for _, r := range name {
		if r == '/' || unicode.IsControl(r) {
			return false
		}
	}

	return true
}

var layerColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// NormalizeLayerColor returns color in its stored form (lower-case
// "#rrggbb"), or ErrMapLayerColorInvalid if it isn't a color of that form.
func NormalizeLayerColor(color string) (string, error) {
	if !layerColorPattern.MatchString(color) {
		return "", ErrMapLayerColorInvalid
	}

	return strings.ToLower(color), nil
}

const mapLayerInfoColumns = "name, color, created_at, updated_at, created_by, updated_by"

// ListMapLayers returns the layers of mapID's version ordered by name,
// without their data. A version without layers (or an unknown one) yields an
// empty list.
func (s *Store) ListMapLayers(ctx context.Context, mapID uuid.UUID, version string) ([]MapLayerInfo, error) {
	layers := []MapLayerInfo{}

	err := s.db.WithContext(ctx).Table("map_version_layers").
		Select(mapLayerInfoColumns).
		Where("map_uuid = ? AND version = ?", mapID, version).
		Order("name ASC").
		Find(&layers).Error
	if err != nil {
		return nil, fmt.Errorf("list map layers: %w", err)
	}

	return layers, nil
}

// GetMapLayer returns one layer with its data, or ErrMapLayerNotFound.
func (s *Store) GetMapLayer(ctx context.Context, mapID uuid.UUID, version, name string) (MapLayerRecord, error) {
	var (
		rec  MapLayerRecord
		data string
	)

	// data is read as text so the driver hands back the JSON document verbatim.
	res := s.db.WithContext(ctx).Raw(`
		SELECT name, color, created_at, updated_at, created_by, updated_by, data::text
		FROM map_version_layers
		WHERE map_uuid = ? AND version = ? AND name = ?
	`, mapID, version, name).Row()

	err := res.Scan(&rec.Name, &rec.Color, &rec.CreatedAt, &rec.UpdatedAt, &rec.CreatedBy, &rec.UpdatedBy, &data)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return MapLayerRecord{}, ErrMapLayerNotFound
		}

		return MapLayerRecord{}, fmt.Errorf("get map layer: %w", err)
	}

	rec.Data = json.RawMessage(data)

	return rec, nil
}

// SetMapLayer creates the layer name on mapID's version, or replaces its data
// if it already exists (keeping its creation time and author). data must be a
// valid JSON document. A non-nil color (see NormalizeLayerColor) is stored
// with the layer; nil keeps the color of an existing layer. It returns
// ErrMapLayerInvalid if that map/version combination doesn't exist in
// map_versions.
func (s *Store) SetMapLayer(ctx context.Context, mapID uuid.UUID, version, name string, data []byte, color *string, actor string) (MapLayerInfo, error) {
	var info MapLayerInfo

	err := s.db.WithContext(ctx).Raw(`
		INSERT INTO map_version_layers (map_uuid, version, name, data, color, created_by, updated_by)
		VALUES (?, ?, ?, ?::jsonb, ?, ?, ?)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET data = EXCLUDED.data,
			color = COALESCE(EXCLUDED.color, map_version_layers.color),
			updated_at = now(), updated_by = EXCLUDED.updated_by
		RETURNING `+mapLayerInfoColumns,
		mapID, version, name, string(data), color, actor, actor).Scan(&info).Error
	if err != nil {
		if isPgErrCode(err, "23503") {
			return MapLayerInfo{}, ErrMapLayerInvalid
		}

		return MapLayerInfo{}, fmt.Errorf("set map layer: %w", err)
	}

	return info, nil
}

// SetMapLayerColor changes the color of an existing layer (nil removes it) and
// records the change as an update, so a sync notices it. color must come from
// NormalizeLayerColor. It returns ErrMapLayerNotFound if the layer doesn't
// exist.
func (s *Store) SetMapLayerColor(ctx context.Context, mapID uuid.UUID, version, name string, color *string, actor string) (MapLayerInfo, error) {
	var info MapLayerInfo

	res := s.db.WithContext(ctx).Raw(`
		UPDATE map_version_layers
		SET color = ?, updated_at = now(), updated_by = ?
		WHERE map_uuid = ? AND version = ? AND name = ?
		RETURNING `+mapLayerInfoColumns,
		color, actor, mapID, version, name).Scan(&info)
	if res.Error != nil {
		return MapLayerInfo{}, fmt.Errorf("set map layer color: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return MapLayerInfo{}, ErrMapLayerNotFound
	}

	return info, nil
}

// DeleteMapLayer removes one layer, or returns ErrMapLayerNotFound if it
// doesn't exist.
func (s *Store) DeleteMapLayer(ctx context.Context, mapID uuid.UUID, version, name string) error {
	res := s.db.WithContext(ctx).Exec(`DELETE FROM map_version_layers WHERE map_uuid = ? AND version = ? AND name = ?`, mapID, version, name)
	if res.Error != nil {
		return fmt.Errorf("delete map layer: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrMapLayerNotFound
	}

	return nil
}

// UpsertSyncedMapLayer creates or overwrites a locally-mirrored layer,
// preserving the remote's CreatedAt/UpdatedAt/CreatedBy/UpdatedBy verbatim
// (mirroring UpsertSyncedGeoObject) rather than resetting them to
// now()/the sync actor. It returns ErrMapLayerInvalid if the version hasn't
// been recorded locally.
func (s *Store) UpsertSyncedMapLayer(ctx context.Context, mapID uuid.UUID, version string, rec MapLayerRecord) error {
	err := s.db.WithContext(ctx).Exec(`
		INSERT INTO map_version_layers (map_uuid, version, name, data, color, created_at, updated_at, created_by, updated_by)
		VALUES (?, ?, ?, ?::jsonb, ?, ?, ?, ?, ?)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET data = EXCLUDED.data, color = EXCLUDED.color, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by
	`, mapID, version, rec.Name, string(rec.Data), rec.Color, rec.CreatedAt, rec.UpdatedAt, rec.CreatedBy, rec.UpdatedBy).Error
	if err != nil {
		if isPgErrCode(err, "23503") {
			return ErrMapLayerInvalid
		}

		return fmt.Errorf("upsert synced map layer: %w", err)
	}

	return nil
}
