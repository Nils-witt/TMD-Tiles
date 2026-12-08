package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// UpsertSyncedGeoObject mirrors a geo object under the remote's UUID, keeping
// its timestamps and authors. g.Groups replaces the local membership, so
// syncMapGeoObjectGroups must run first. map_uuid and version are only set on
// insert, since they're immutable.
func (s *Store) UpsertSyncedGeoObject(ctx context.Context, g domain.GeoObjectRecord) (domain.GeoObjectRecord, error) {
	var out domain.GeoObjectRecord

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error

		out, err = queryOne[domain.GeoObjectRecord](ctx, tx, `
			INSERT INTO geo_objects (uuid, map_uuid, version, name, external_id, latitude, longitude, street, housenumber, postcode, city, city_district, created_at, updated_at, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
			ON CONFLICT (uuid) DO UPDATE
			SET name = EXCLUDED.name, external_id = EXCLUDED.external_id, latitude = EXCLUDED.latitude,
				longitude = EXCLUDED.longitude, street = EXCLUDED.street, housenumber = EXCLUDED.housenumber,
				postcode = EXCLUDED.postcode, city = EXCLUDED.city, city_district = EXCLUDED.city_district,
				updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by
			RETURNING `+geoObjectColumns,
			g.UUID, g.MapUUID, g.Version, g.Name, g.ExternalID, g.Latitude, g.Longitude, g.Street, g.HouseNumber,
			g.Postcode, g.City, g.CityDistrict, g.CreatedAt, g.UpdatedAt, g.CreatedBy, g.UpdatedBy)
		if err != nil {
			return err
		}

		return replaceGeoObjectGroups(ctx, tx, g.MapUUID, g.Version, g.UUID, g.Groups)
	})
	if err != nil {
		if errors.Is(err, domain.ErrGeoObjectGroupInvalid) {
			return domain.GeoObjectRecord{}, domain.ErrGeoObjectGroupInvalid
		}

		if isPgErrCode(err, "23503") {
			return domain.GeoObjectRecord{}, domain.ErrGeoObjectInvalid
		}

		return domain.GeoObjectRecord{}, fmt.Errorf("upsert synced geo object: %w", err)
	}

	out.Groups = dedupSortedStrings(g.Groups)

	return out, nil
}
