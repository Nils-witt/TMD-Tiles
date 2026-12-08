package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

const geoObjectGroupInfoColumns = "name, color, created_at, updated_at, created_by, updated_by"

// ListGeoObjectGroups returns the groups of mapID's version ordered by name.
func (s *Store) ListGeoObjectGroups(ctx context.Context, mapID uuid.UUID, version string) ([]domain.GeoObjectGroupInfo, error) {
	groups, err := queryAll[domain.GeoObjectGroupInfo](ctx, s.db, `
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
func (s *Store) SetGeoObjectGroup(ctx context.Context, mapID uuid.UUID, version, name string, color *string, actor string) (domain.GeoObjectGroupInfo, error) {
	info, err := queryOne[domain.GeoObjectGroupInfo](ctx, s.db, `
		INSERT INTO geo_object_groups (map_uuid, version, name, color, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET color = COALESCE(EXCLUDED.color, geo_object_groups.color),
			updated_at = now(), updated_by = EXCLUDED.updated_by
		RETURNING `+geoObjectGroupInfoColumns,
		mapID, version, name, color, actor)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return domain.GeoObjectGroupInfo{}, domain.ErrGeoObjectGroupInvalid
		}

		return domain.GeoObjectGroupInfo{}, fmt.Errorf("set geo object group: %w", err)
	}

	return info, nil
}

// SetGeoObjectGroupColor records the change as an update, so a sync notices it.
// color must come from NormalizeGeoObjectGroupColor; nil removes it.
func (s *Store) SetGeoObjectGroupColor(ctx context.Context, mapID uuid.UUID, version, name string, color *string, actor string) (domain.GeoObjectGroupInfo, error) {
	info, err := queryOne[domain.GeoObjectGroupInfo](ctx, s.db, `
		UPDATE geo_object_groups
		SET color = $4, updated_at = now(), updated_by = $5
		WHERE map_uuid = $1 AND version = $2 AND name = $3
		RETURNING `+geoObjectGroupInfoColumns,
		mapID, version, name, color, actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.GeoObjectGroupInfo{}, domain.ErrGeoObjectGroupNotFound
	}

	if err != nil {
		return domain.GeoObjectGroupInfo{}, fmt.Errorf("set geo object group color: %w", err)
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
		return domain.ErrGeoObjectGroupNotFound
	}

	return nil
}

// UpsertSyncedGeoObjectGroup keeps the remote's timestamps and authors
// verbatim. It returns ErrGeoObjectGroupInvalid if the version isn't recorded
// locally.
func (s *Store) UpsertSyncedGeoObjectGroup(ctx context.Context, mapID uuid.UUID, version string, g domain.GeoObjectGroupInfo) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO geo_object_groups (map_uuid, version, name, color, created_at, updated_at, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (map_uuid, version, name) DO UPDATE
		SET color = EXCLUDED.color, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by
	`, mapID, version, g.Name, g.Color, g.CreatedAt, g.UpdatedAt, g.CreatedBy, g.UpdatedBy)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return domain.ErrGeoObjectGroupInvalid
		}

		return fmt.Errorf("upsert synced geo object group: %w", err)
	}

	return nil
}
