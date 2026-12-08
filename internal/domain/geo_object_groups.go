package domain

import (
	"errors"
	"strings"
	"time"
)

// MaxGeoObjectGroupNameRunes is the longest name a geo object group may have.
const MaxGeoObjectGroupNameRunes = 64

var (
	// ErrGeoObjectGroupNotFound reports a missing geo object group.
	ErrGeoObjectGroupNotFound = errors.New("geo object group not found")
	// ErrGeoObjectGroupColorInvalid reports a color that isn't "#rrggbb".
	ErrGeoObjectGroupColorInvalid = errors.New("group color must be #rrggbb")
	// ErrGeoObjectGroupInvalid reports a map or version that doesn't exist.
	ErrGeoObjectGroupInvalid = errors.New("map or version does not exist")
)

// GeoObjectGroupInfo describes one geo object group of a map version.
type GeoObjectGroupInfo struct {
	Name string `json:"name" db:"name"`
	// Color is nil when the client picks one.
	Color     *string   `json:"color" db:"color"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	UpdatedBy string    `json:"updatedBy" db:"updated_by"`
}

// ValidGeoObjectGroupName applies ValidLayerName's rules: groups are also URL
// path segments, and their name is their identity.
func ValidGeoObjectGroupName(name string) bool {
	return validEntityName(name, MaxGeoObjectGroupNameRunes)
}

// NormalizeGeoObjectGroupColor lower-cases a "#rrggbb" color, or returns
// ErrGeoObjectGroupColorInvalid.
func NormalizeGeoObjectGroupColor(color string) (string, error) {
	if !layerColorPattern.MatchString(color) {
		return "", ErrGeoObjectGroupColorInvalid
	}

	return strings.ToLower(color), nil
}
