package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

const mapLayerInfoColumns = "name, color, created_at, updated_at, created_by, updated_by"

// ListMapLayers returns the layers of mapID's version ordered by name, without
// their data.
func (s *Store) ListMapLayers(ctx context.Context, mapID uuid.UUID, version string) ([]domain.MapLayerInfo, error) {
	layers, err := queryAll[domain.MapLayerInfo](ctx, s.db, `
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
func (s *Store) GetMapLayer(ctx context.Context, mapID uuid.UUID, version, name string) (domain.MapLayerRecord, error) {
	var (
		rec  domain.MapLayerRecord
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
			return domain.MapLayerRecord{}, domain.ErrMapLayerNotFound
		}

		return domain.MapLayerRecord{}, fmt.Errorf("get map layer: %w", err)
	}

	rec.Data = json.RawMessage(data)

	return rec, nil
}

// SetMapLayer creates the layer or replaces its data, which must be valid JSON.
// A nil color keeps an existing layer's color. It returns ErrMapLayerInvalid
// for an unknown map version.
func (s *Store) SetMapLayer(ctx context.Context, mapID uuid.UUID, version, name string, data []byte, color *string, actor string) (domain.MapLayerInfo, error) {
	info, err := queryOne[domain.MapLayerInfo](ctx, s.db, `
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
			return domain.MapLayerInfo{}, domain.ErrMapLayerInvalid
		}

		return domain.MapLayerInfo{}, fmt.Errorf("set map layer: %w", err)
	}

	return info, nil
}

// SetMapLayerColor records the change as an update, so a sync notices it. color
// must come from NormalizeLayerColor; nil removes it.
func (s *Store) SetMapLayerColor(ctx context.Context, mapID uuid.UUID, version, name string, color *string, actor string) (domain.MapLayerInfo, error) {
	info, err := queryOne[domain.MapLayerInfo](ctx, s.db, `
		UPDATE map_version_layers
		SET color = $4, updated_at = now(), updated_by = $5
		WHERE map_uuid = $1 AND version = $2 AND name = $3
		RETURNING `+mapLayerInfoColumns,
		mapID, version, name, color, actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.MapLayerInfo{}, domain.ErrMapLayerNotFound
	}

	if err != nil {
		return domain.MapLayerInfo{}, fmt.Errorf("set map layer color: %w", err)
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
		return domain.ErrMapLayerNotFound
	}

	return nil
}

// UpsertSyncedMapLayer keeps the remote's timestamps and authors verbatim. It
// returns ErrMapLayerInvalid if the version isn't recorded locally.
func (s *Store) UpsertSyncedMapLayer(ctx context.Context, mapID uuid.UUID, version string, rec domain.MapLayerRecord) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO map_version_layers (map_uuid, version, name, data, color, created_at, updated_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4::text::jsonb, $5, $6, $7, $8, $9)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET data = EXCLUDED.data, color = EXCLUDED.color, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by
	`, mapID, version, rec.Name, string(rec.Data), rec.Color, rec.CreatedAt, rec.UpdatedAt, rec.CreatedBy, rec.UpdatedBy)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return domain.ErrMapLayerInvalid
		}

		return fmt.Errorf("upsert synced map layer: %w", err)
	}

	return nil
}
