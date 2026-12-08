package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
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
