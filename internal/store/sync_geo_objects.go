package store

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// UpsertSyncedGeoObject mirrors a geo object under the remote's UUID, keeping
// its timestamps and authors. g.Groups replaces the local membership, so
// syncMapGeoObjectGroups must run first. map_uuid and version are only set on
// insert, since they're immutable.
func (s *Store) UpsertSyncedGeoObject(ctx context.Context, g GeoObjectRecord) (GeoObjectRecord, error) {
	var out GeoObjectRecord

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Exec(`
			INSERT INTO geo_objects (uuid, map_uuid, version, name, external_id, latitude, longitude, street, housenumber, postcode, city, city_district, created_at, updated_at, created_by, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (uuid) DO UPDATE
			SET name = ?, external_id = ?, latitude = ?, longitude = ?, street = ?, housenumber = ?, postcode = ?, city = ?, city_district = ?, updated_at = ?, updated_by = ?
		`, g.UUID, g.MapUUID, g.Version, g.Name, g.ExternalID, g.Latitude, g.Longitude, g.Street, g.HouseNumber, g.Postcode, g.City, g.CityDistrict, g.CreatedAt, g.UpdatedAt, g.CreatedBy, g.UpdatedBy,
			g.Name, g.ExternalID, g.Latitude, g.Longitude, g.Street, g.HouseNumber, g.Postcode, g.City, g.CityDistrict, g.UpdatedAt, g.UpdatedBy).Error
		if err != nil {
			return err
		}

		if err := replaceGeoObjectGroups(tx, g.MapUUID, g.Version, g.UUID, g.Groups); err != nil {
			return err
		}

		return tx.Where("uuid = ?", g.UUID).Take(&out).Error
	})
	if err != nil {
		if errors.Is(err, ErrGeoObjectGroupInvalid) {
			return GeoObjectRecord{}, ErrGeoObjectGroupInvalid
		}

		if isPgErrCode(err, "23503") {
			return GeoObjectRecord{}, ErrGeoObjectInvalid
		}

		return GeoObjectRecord{}, fmt.Errorf("upsert synced geo object: %w", err)
	}

	out.Groups = dedupSortedStrings(g.Groups)

	return out, nil
}
