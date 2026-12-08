package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	// ErrGeoObjectNotFound reports a missing geo object.
	ErrGeoObjectNotFound = errors.New("geo object not found")
	// ErrGeoObjectInvalid reports a map or version that doesn't exist.
	ErrGeoObjectInvalid = errors.New("map or version does not exist")
)

// GeoObjectRecord is a point of interest attached to a specific map version.
type GeoObjectRecord struct {
	UUID       uuid.UUID `json:"uuid" db:"uuid"`
	MapUUID    uuid.UUID `json:"mapUuid" db:"map_uuid"`
	Version    string    `json:"version" db:"version"`
	Name       string    `json:"name" db:"name"`
	ExternalID string    `json:"externalId" db:"external_id"`
	Latitude   float64   `json:"latitude" db:"latitude"`
	Longitude  float64   `json:"longitude" db:"longitude"`
	Street     string    `json:"street" db:"street"`
	// HouseNumber's column is "housenumber", not the default snake_case.
	HouseNumber  string    `json:"housenumber" db:"housenumber"`
	Postcode     string    `json:"postcode" db:"postcode"`
	City         string    `json:"city" db:"city"`
	CityDistrict string    `json:"cityDistrict" db:"city_district"`
	CreatedAt    time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt    time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy    string    `json:"createdBy" db:"created_by"`
	UpdatedBy    string    `json:"updatedBy" db:"updated_by"`
	// Groups has no column: it's read from and written to
	// geo_object_group_members.
	Groups []string `json:"groups" db:"-"`
}

const geoObjectColumns = `uuid, map_uuid, version, name, external_id, latitude, longitude, street, housenumber,
	postcode, city, city_district, created_at, updated_at, created_by, updated_by`

// GeoObjectInput holds the writable fields of a geo object for
// CreateGeoObject and UpdateGeoObject.
type GeoObjectInput struct {
	Name         string
	ExternalID   string
	Latitude     float64
	Longitude    float64
	Street       string
	HouseNumber  string
	Postcode     string
	City         string
	CityDistrict string
	// Groups replaces the object's group memberships.
	Groups []string
	// Actor is recorded as updated_by, and as created_by on create.
	Actor string
}

// CreateGeoObject returns ErrGeoObjectInvalid for an unknown map version and
// ErrGeoObjectGroupInvalid for an unknown group.
func (s *Store) CreateGeoObject(ctx context.Context, mapID uuid.UUID, version string, in GeoObjectInput) (GeoObjectRecord, error) {
	var g GeoObjectRecord

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error

		g, err = queryOne[GeoObjectRecord](ctx, tx, `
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
		if errors.Is(err, ErrGeoObjectGroupInvalid) {
			return GeoObjectRecord{}, ErrGeoObjectGroupInvalid
		}

		if isPgErrCode(err, "23503") {
			return GeoObjectRecord{}, ErrGeoObjectInvalid
		}

		return GeoObjectRecord{}, fmt.Errorf("create geo object: %w", err)
	}

	g.Groups = dedupSortedStrings(in.Groups)

	return g, nil
}

// GeoObjectFilter filters ListGeoObjects. Its bounding box must be set whole
// or not at all, which the handler enforces; apply only checks MinLat.
type GeoObjectFilter struct {
	Name         string // substring, case-insensitive
	ExternalID   string // exact match
	Street       string // substring, case-insensitive
	Postcode     string // exact match
	City         string // substring, case-insensitive
	CityDistrict string // substring, case-insensitive
	CreatedBy    string // exact match

	MinLat, MaxLat, MinLon, MaxLon *float64
}

// apply adds f's set filters to c.
func (f GeoObjectFilter) apply(c *conds) {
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
func (s *Store) ListGeoObjects(ctx context.Context, mapID uuid.UUID, version string, filter GeoObjectFilter) ([]GeoObjectRecord, error) {
	var c conds

	c.add("map_uuid = " + c.arg(mapID))
	c.add("version = " + c.arg(version))
	filter.apply(&c)

	objects, err := queryAll[GeoObjectRecord](ctx, s.db,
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
func (s *Store) GetGeoObject(ctx context.Context, id uuid.UUID) (GeoObjectRecord, error) {
	g, err := queryOne[GeoObjectRecord](ctx, s.db, `SELECT `+geoObjectColumns+` FROM geo_objects WHERE uuid = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return GeoObjectRecord{}, ErrGeoObjectNotFound
	}

	if err != nil {
		return GeoObjectRecord{}, fmt.Errorf("get geo object: %w", err)
	}

	names, err := geoObjectGroupNames(ctx, s.db, g.UUID)
	if err != nil {
		return GeoObjectRecord{}, err
	}

	g.Groups = names

	return g, nil
}

// UpdateGeoObject overwrites everything but the map and version, which are
// immutable. Scoping by mapID and version reports a mismatch as
// ErrGeoObjectNotFound in one query. It returns ErrGeoObjectGroupInvalid for an
// unknown group.
func (s *Store) UpdateGeoObject(ctx context.Context, mapID uuid.UUID, version string, id uuid.UUID, in GeoObjectInput) (GeoObjectRecord, error) {
	var g GeoObjectRecord

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error

		g, err = queryOne[GeoObjectRecord](ctx, tx, `
			UPDATE geo_objects SET name = $4, external_id = $5, latitude = $6, longitude = $7, street = $8,
				housenumber = $9, postcode = $10, city = $11, city_district = $12, updated_by = $13, updated_at = now()
			WHERE uuid = $1 AND map_uuid = $2 AND version = $3
			RETURNING `+geoObjectColumns,
			id, mapID, version, in.Name, in.ExternalID, in.Latitude, in.Longitude, in.Street, in.HouseNumber,
			in.Postcode, in.City, in.CityDistrict, in.Actor)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGeoObjectNotFound
		}

		if err != nil {
			return err
		}

		return replaceGeoObjectGroups(ctx, tx, mapID, version, id, in.Groups)
	})
	if err != nil {
		if errors.Is(err, ErrGeoObjectNotFound) || errors.Is(err, ErrGeoObjectGroupInvalid) {
			return GeoObjectRecord{}, err
		}

		return GeoObjectRecord{}, fmt.Errorf("update geo object: %w", err)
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
		return ErrGeoObjectNotFound
	}

	return nil
}
