package store

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// UpsertSyncedGeoObject creates or overwrites a locally-mirrored geo object
// under the remote's own UUID (never a fresh uuid.NewV7(), matching UpsertSyncedMap),
// preserving the remote's CreatedAt/UpdatedAt/CreatedBy/UpdatedBy verbatim
// for historical fidelity rather than resetting them to now()/the sync actor
// — mirroring RecordSyncedMapVersion's philosophy for versions. Takes the
// whole record rather than positional params (unlike CreateGeoObject):
// the caller already has one fully formed from Client.ListGeoObjects,
// including g.Groups, which fully replaces the local geo object's group
// membership (see replaceGeoObjectGroups) — the caller's own
// syncMapGeoObjectGroups must therefore run first so those groups already
// exist locally. map_uuid/version are only ever set on insert, never on
// conflict, since they're immutable after creation (see UpdateGeoObject).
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
