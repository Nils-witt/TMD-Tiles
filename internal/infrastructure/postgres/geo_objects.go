package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

const geoObjectColumns = `uuid, map_uuid, version, name, external_id, latitude, longitude, street, housenumber,
	postcode, city, city_district, created_at, updated_at, created_by, updated_by`

// CreateGeoObject returns ErrGeoObjectInvalid for an unknown map version and
// ErrGeoObjectGroupInvalid for an unknown group.
func (s *Store) CreateGeoObject(ctx context.Context, mapID uuid.UUID, version string, in domain.GeoObjectInput) (domain.GeoObjectRecord, error) {
	var g domain.GeoObjectRecord

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error

		g, err = queryOne[domain.GeoObjectRecord](ctx, tx, `
			INSERT INTO geo_objects (uuid, map_uuid, version, name, external_id, latitude, longitude, street, housenumber,
				postcode, city, city_district, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)
			RETURNING `+geoObjectColumns,
			uuid.Must(uuid.NewV7()), mapID, version, in.Name, in.ExternalID, in.Latitude, in.Longitude, in.Street,
			in.HouseNumber, in.Postcode, in.City, in.CityDistrict, in.Actor)
		if err != nil {
			return err
		}

		return replaceGeoObjectGroups(ctx, tx, mapID, version, g.UUID, in.Groups)
	})
	if err != nil {
		if errors.Is(err, domain.ErrGeoObjectGroupInvalid) {
			return domain.GeoObjectRecord{}, domain.ErrGeoObjectGroupInvalid
		}

		if isPgErrCode(err, "23503") {
			return domain.GeoObjectRecord{}, domain.ErrGeoObjectInvalid
		}

		return domain.GeoObjectRecord{}, fmt.Errorf("create geo object: %w", err)
	}

	g.Groups = dedupSortedStrings(in.Groups)

	return g, nil
}

// addGeoObjectFilter adds f's set filters to c.
func (c *conds) addGeoObjectFilter(f domain.GeoObjectFilter) {
	substrings := []struct{ column, value string }{
		{"name", f.Name}, {"street", f.Street}, {"city", f.City}, {"city_district", f.CityDistrict},
	}
	for _, sub := range substrings {
		if sub.value != "" {
			c.add(sub.column + " ILIKE " + c.arg("%"+sub.value+"%"))
		}
	}

	exact := []struct{ column, value string }{
		{"external_id", f.ExternalID}, {"postcode", f.Postcode}, {"created_by", f.CreatedBy},
	}
	for _, e := range exact {
		if e.value != "" {
			c.add(e.column + " = " + c.arg(e.value))
		}
	}

	if f.MinLat != nil {
		c.add("latitude BETWEEN " + c.arg(*f.MinLat) + " AND " + c.arg(*f.MaxLat) +
			" AND longitude BETWEEN " + c.arg(*f.MinLon) + " AND " + c.arg(*f.MaxLon))
	}
}

// ListGeoObjects returns the geo objects of mapID's version matching filter,
// oldest first.
func (s *Store) ListGeoObjects(ctx context.Context, mapID uuid.UUID, version string, filter domain.GeoObjectFilter) ([]domain.GeoObjectRecord, error) {
	var c conds

	c.add("map_uuid = " + c.arg(mapID))
	c.add("version = " + c.arg(version))
	c.addGeoObjectFilter(filter)

	objects, err := queryAll[domain.GeoObjectRecord](ctx, s.db,
		`SELECT `+geoObjectColumns+` FROM geo_objects`+c.where()+` ORDER BY created_at ASC`, c.args...)
	if err != nil {
		return nil, fmt.Errorf("list geo objects: %w", err)
	}

	groupsByObject, err := geoObjectGroupsByObject(ctx, s.db, mapID, version)
	if err != nil {
		return nil, err
	}

	for i := range objects {
		objects[i].Groups = groupsByObject[objects[i].UUID]
	}

	return objects, nil
}

// GetGeoObject returns ErrGeoObjectNotFound if id doesn't exist.
func (s *Store) GetGeoObject(ctx context.Context, id uuid.UUID) (domain.GeoObjectRecord, error) {
	g, err := queryOne[domain.GeoObjectRecord](ctx, s.db, `SELECT `+geoObjectColumns+` FROM geo_objects WHERE uuid = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.GeoObjectRecord{}, domain.ErrGeoObjectNotFound
	}

	if err != nil {
		return domain.GeoObjectRecord{}, fmt.Errorf("get geo object: %w", err)
	}

	names, err := geoObjectGroupNames(ctx, s.db, g.UUID)
	if err != nil {
		return domain.GeoObjectRecord{}, err
	}

	g.Groups = names

	return g, nil
}

// UpdateGeoObject overwrites everything but the map and version, which are
// immutable. Scoping by mapID and version reports a mismatch as
// ErrGeoObjectNotFound in one query. It returns ErrGeoObjectGroupInvalid for an
// unknown group.
func (s *Store) UpdateGeoObject(ctx context.Context, mapID uuid.UUID, version string, id uuid.UUID, in domain.GeoObjectInput) (domain.GeoObjectRecord, error) {
	var g domain.GeoObjectRecord

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error

		g, err = queryOne[domain.GeoObjectRecord](ctx, tx, `
			UPDATE geo_objects SET name = $4, external_id = $5, latitude = $6, longitude = $7, street = $8,
				housenumber = $9, postcode = $10, city = $11, city_district = $12, updated_by = $13, updated_at = now()
			WHERE uuid = $1 AND map_uuid = $2 AND version = $3
			RETURNING `+geoObjectColumns,
			id, mapID, version, in.Name, in.ExternalID, in.Latitude, in.Longitude, in.Street, in.HouseNumber,
			in.Postcode, in.City, in.CityDistrict, in.Actor)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrGeoObjectNotFound
		}

		if err != nil {
			return err
		}

		return replaceGeoObjectGroups(ctx, tx, mapID, version, id, in.Groups)
	})
	if err != nil {
		if errors.Is(err, domain.ErrGeoObjectNotFound) || errors.Is(err, domain.ErrGeoObjectGroupInvalid) {
			return domain.GeoObjectRecord{}, err
		}

		return domain.GeoObjectRecord{}, fmt.Errorf("update geo object: %w", err)
	}

	g.Groups = dedupSortedStrings(in.Groups)

	return g, nil
}

// DeleteGeoObject returns ErrGeoObjectNotFound if no row of mapID's version
// matched.
func (s *Store) DeleteGeoObject(ctx context.Context, mapID uuid.UUID, version string, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM geo_objects WHERE uuid = $1 AND map_uuid = $2 AND version = $3`, id, mapID, version)
	if err != nil {
		return fmt.Errorf("delete geo object: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return domain.ErrGeoObjectNotFound
	}

	return nil
}
