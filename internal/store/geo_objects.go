package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrGeoObjectNotFound reports a missing geo object.
	ErrGeoObjectNotFound = errors.New("geo object not found")
	// ErrGeoObjectInvalid reports a map or version that doesn't exist.
	ErrGeoObjectInvalid = errors.New("map or version does not exist")
)

// GeoObjectRecord is a point of interest attached to a specific map version.
type GeoObjectRecord struct {
	UUID       uuid.UUID `json:"uuid" gorm:"column:uuid;type:uuid;primaryKey"`
	MapUUID    uuid.UUID `json:"mapUuid" gorm:"column:map_uuid;type:uuid;not null;index:idx_geo_objects_map_version"`
	Version    string    `json:"version" gorm:"column:version;not null;index:idx_geo_objects_map_version"`
	Name       string    `json:"name" gorm:"column:name;not null"`
	ExternalID string    `json:"externalId" gorm:"column:external_id;not null;default:''"`
	Latitude   float64   `json:"latitude" gorm:"column:latitude;not null"`
	Longitude  float64   `json:"longitude" gorm:"column:longitude;not null"`
	Street     string    `json:"street" gorm:"column:street;not null;default:''"`
	// HouseNumber's column is "housenumber", not the default snake_case.
	HouseNumber  string    `json:"housenumber" gorm:"column:housenumber;not null;default:''"`
	Postcode     string    `json:"postcode" gorm:"column:postcode;not null;default:''"`
	City         string    `json:"city" gorm:"column:city;not null;default:''"`
	CityDistrict string    `json:"cityDistrict" gorm:"column:city_district;not null;default:''"`
	CreatedAt    time.Time `json:"createdAt" gorm:"column:created_at;not null;default:now()"`
	UpdatedAt    time.Time `json:"updatedAt" gorm:"column:updated_at;not null;default:now()"`
	CreatedBy    string    `json:"createdBy" gorm:"column:created_by;not null"`
	UpdatedBy    string    `json:"updatedBy" gorm:"column:updated_by;not null"`
	// Groups has no column: it's read from and written to
	// geo_object_group_members.
	Groups []string `json:"groups" gorm:"-"`
}

// TableName implements the gorm.Tabler interface.
func (GeoObjectRecord) TableName() string { return "geo_objects" }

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
	g := GeoObjectRecord{
		UUID:         uuid.Must(uuid.NewV7()),
		MapUUID:      mapID,
		Version:      version,
		Name:         in.Name,
		ExternalID:   in.ExternalID,
		Latitude:     in.Latitude,
		Longitude:    in.Longitude,
		Street:       in.Street,
		HouseNumber:  in.HouseNumber,
		Postcode:     in.Postcode,
		City:         in.City,
		CityDistrict: in.CityDistrict,
		CreatedBy:    in.Actor,
		UpdatedBy:    in.Actor,
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&g).Error; err != nil {
			return err
		}

		return replaceGeoObjectGroups(tx, mapID, version, g.UUID, in.Groups)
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
// or not at all, which the handler enforces; Scope only checks MinLat.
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

// Scope applies f's set filters as WHERE conditions.
func (f GeoObjectFilter) Scope() func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if f.Name != "" {
			db = db.Where("name ILIKE ?", "%"+f.Name+"%")
		}

		if f.ExternalID != "" {
			db = db.Where("external_id = ?", f.ExternalID)
		}

		if f.Street != "" {
			db = db.Where("street ILIKE ?", "%"+f.Street+"%")
		}

		if f.Postcode != "" {
			db = db.Where("postcode = ?", f.Postcode)
		}

		if f.City != "" {
			db = db.Where("city ILIKE ?", "%"+f.City+"%")
		}

		if f.CityDistrict != "" {
			db = db.Where("city_district ILIKE ?", "%"+f.CityDistrict+"%")
		}

		if f.CreatedBy != "" {
			db = db.Where("created_by = ?", f.CreatedBy)
		}

		if f.MinLat != nil {
			db = db.Where("latitude BETWEEN ? AND ? AND longitude BETWEEN ? AND ?", *f.MinLat, *f.MaxLat, *f.MinLon, *f.MaxLon)
		}

		return db
	}
}

// ListGeoObjects returns the geo objects of mapID's version matching filter,
// oldest first.
func (s *Store) ListGeoObjects(ctx context.Context, mapID uuid.UUID, version string, filter GeoObjectFilter) ([]GeoObjectRecord, error) {
	objects := []GeoObjectRecord{}

	err := s.db.WithContext(ctx).
		Where("map_uuid = ? AND version = ?", mapID, version).
		Scopes(filter.Scope()).
		Order("created_at ASC").
		Find(&objects).Error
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
	var g GeoObjectRecord

	err := s.db.WithContext(ctx).Where("uuid = ?", id).Take(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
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

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&GeoObjectRecord{}).
			Where("uuid = ? AND map_uuid = ? AND version = ?", id, mapID, version).
			Updates(map[string]any{
				colName:         in.Name,
				"external_id":   in.ExternalID,
				"latitude":      in.Latitude,
				"longitude":     in.Longitude,
				"street":        in.Street,
				"housenumber":   in.HouseNumber,
				"postcode":      in.Postcode,
				"city":          in.City,
				"city_district": in.CityDistrict,
				colUpdatedBy:    in.Actor,
				colUpdatedAt:    gorm.Expr("now()"),
			})
		if res.Error != nil {
			return res.Error
		}

		if res.RowsAffected == 0 {
			return ErrGeoObjectNotFound
		}

		if err := replaceGeoObjectGroups(tx, mapID, version, id, in.Groups); err != nil {
			return err
		}

		return tx.Where("uuid = ?", id).Take(&g).Error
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
	res := s.db.WithContext(ctx).Where("uuid = ? AND map_uuid = ? AND version = ?", id, mapID, version).Delete(&GeoObjectRecord{})
	if res.Error != nil {
		return fmt.Errorf("delete geo object: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrGeoObjectNotFound
	}

	return nil
}
