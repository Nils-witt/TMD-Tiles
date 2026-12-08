package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MaxLayerNameRunes is the longest name a map layer may have.
const MaxLayerNameRunes = 64

var (
	// ErrMapLayerNotFound reports a missing map layer.
	ErrMapLayerNotFound = errors.New("map layer not found")
	// ErrMapLayerColorInvalid reports a color that isn't "#rrggbb".
	ErrMapLayerColorInvalid = errors.New("layer color must be #rrggbb")
	// ErrMapLayerInvalid reports a map or version that doesn't exist.
	ErrMapLayerInvalid = errors.New("map or version does not exist")
)

// MapLayerInfo describes a layer without its potentially large data.
type MapLayerInfo struct {
	Name string `json:"name" db:"name"`
	// Color is nil when the client picks one.
	Color     *string   `json:"color" db:"color"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	UpdatedBy string    `json:"updatedBy" db:"updated_by"`
}

// MapLayerRecord is a layer together with its GeoJSON document.
type MapLayerRecord struct {
	MapLayerInfo

	Data json.RawMessage `json:"-"`
}

// ValidLayerName allows 1 to MaxLayerNameRunes characters without surrounding
// whitespace, control characters or "/" (names are URL path segments), and not
// "." or "..".
func ValidLayerName(name string) bool {
	return validEntityName(name, MaxLayerNameRunes)
}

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

// NormalizeLayerColor lower-cases a "#rrggbb" color, or returns
// ErrMapLayerColorInvalid.
func NormalizeLayerColor(color string) (string, error) {
	if !layerColorPattern.MatchString(color) {
		return "", ErrMapLayerColorInvalid
	}

	return strings.ToLower(color), nil
}

const mapLayerInfoColumns = "name, color, created_at, updated_at, created_by, updated_by"

// ListMapLayers returns the layers of mapID's version ordered by name, without
// their data.
func (s *Store) ListMapLayers(ctx context.Context, mapID uuid.UUID, version string) ([]MapLayerInfo, error) {
	layers, err := queryAll[MapLayerInfo](ctx, s.db, `
		SELECT `+mapLayerInfoColumns+` FROM map_version_layers
		WHERE map_uuid = $1 AND version = $2
		ORDER BY name ASC
	`, mapID, version)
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

	// Read as text so the driver hands back the JSON verbatim.
	err := s.db.QueryRow(ctx, `
		SELECT name, color, created_at, updated_at, created_by, updated_by, data::text
		FROM map_version_layers
		WHERE map_uuid = $1 AND version = $2 AND name = $3
	`, mapID, version, name).Scan(&rec.Name, &rec.Color, &rec.CreatedAt, &rec.UpdatedAt, &rec.CreatedBy, &rec.UpdatedBy, &data)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MapLayerRecord{}, ErrMapLayerNotFound
		}

		return MapLayerRecord{}, fmt.Errorf("get map layer: %w", err)
	}

	rec.Data = json.RawMessage(data)

	return rec, nil
}

// SetMapLayer creates the layer or replaces its data, which must be valid JSON.
// A nil color keeps an existing layer's color. It returns ErrMapLayerInvalid
// for an unknown map version.
func (s *Store) SetMapLayer(ctx context.Context, mapID uuid.UUID, version, name string, data []byte, color *string, actor string) (MapLayerInfo, error) {
	info, err := queryOne[MapLayerInfo](ctx, s.db, `
		INSERT INTO map_version_layers (map_uuid, version, name, data, color, created_by, updated_by)
		VALUES ($1, $2, $3, $4::text::jsonb, $5, $6, $6)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET data = EXCLUDED.data,
			color = COALESCE(EXCLUDED.color, map_version_layers.color),
			updated_at = now(), updated_by = EXCLUDED.updated_by
		RETURNING `+mapLayerInfoColumns,
		mapID, version, name, string(data), color, actor)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return MapLayerInfo{}, ErrMapLayerInvalid
		}

		return MapLayerInfo{}, fmt.Errorf("set map layer: %w", err)
	}

	return info, nil
}

// SetMapLayerColor records the change as an update, so a sync notices it. color
// must come from NormalizeLayerColor; nil removes it.
func (s *Store) SetMapLayerColor(ctx context.Context, mapID uuid.UUID, version, name string, color *string, actor string) (MapLayerInfo, error) {
	info, err := queryOne[MapLayerInfo](ctx, s.db, `
		UPDATE map_version_layers
		SET color = $4, updated_at = now(), updated_by = $5
		WHERE map_uuid = $1 AND version = $2 AND name = $3
		RETURNING `+mapLayerInfoColumns,
		mapID, version, name, color, actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return MapLayerInfo{}, ErrMapLayerNotFound
	}

	if err != nil {
		return MapLayerInfo{}, fmt.Errorf("set map layer color: %w", err)
	}

	return info, nil
}

// DeleteMapLayer returns ErrMapLayerNotFound if the layer doesn't exist.
func (s *Store) DeleteMapLayer(ctx context.Context, mapID uuid.UUID, version, name string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM map_version_layers WHERE map_uuid = $1 AND version = $2 AND name = $3`, mapID, version, name)
	if err != nil {
		return fmt.Errorf("delete map layer: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrMapLayerNotFound
	}

	return nil
}

// UpsertSyncedMapLayer keeps the remote's timestamps and authors verbatim. It
// returns ErrMapLayerInvalid if the version isn't recorded locally.
func (s *Store) UpsertSyncedMapLayer(ctx context.Context, mapID uuid.UUID, version string, rec MapLayerRecord) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO map_version_layers (map_uuid, version, name, data, color, created_at, updated_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4::text::jsonb, $5, $6, $7, $8, $9)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET data = EXCLUDED.data, color = EXCLUDED.color, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by
	`, mapID, version, rec.Name, string(rec.Data), rec.Color, rec.CreatedAt, rec.UpdatedAt, rec.CreatedBy, rec.UpdatedBy)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return ErrMapLayerInvalid
		}

		return fmt.Errorf("upsert synced map layer: %w", err)
	}

	return nil
}
