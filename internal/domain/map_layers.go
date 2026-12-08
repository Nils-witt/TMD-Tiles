package domain

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxLayerNameRunes is the longest name a map layer may have.
const MaxLayerNameRunes = 64

var (
	// ErrMapLayerNotFound reports a missing map layer.
	ErrMapLayerNotFound = errors.New("map layer not found")
	// ErrMapLayerColorInvalid reports a color that isn't "#rrggbb".
	ErrMapLayerColorInvalid = errors.New("layer color must be #rrggbb")
	// ErrMapLayerInvalid reports a map or version that doesn't exist.
	ErrMapLayerInvalid = errors.New("map or version does not exist")
)

// MapLayerInfo describes a layer without its potentially large data.
type MapLayerInfo struct {
	Name string `json:"name" db:"name"`
	// Color is nil when the client picks one.
	Color     *string   `json:"color" db:"color"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	UpdatedBy string    `json:"updatedBy" db:"updated_by"`
}

// MapLayerRecord is a layer together with its GeoJSON document.
type MapLayerRecord struct {
	MapLayerInfo

	Data json.RawMessage `json:"-"`
}

// ValidLayerName allows 1 to MaxLayerNameRunes characters without surrounding
// whitespace, control characters or "/" (names are URL path segments), and not
// "." or "..".
func ValidLayerName(name string) bool {
	return validEntityName(name, MaxLayerNameRunes)
}

func validEntityName(name string, maxRunes int) bool {
	if name == "" || name == "." || name == ".." || name != strings.TrimSpace(name) {
		return false
	}

	if utf8.RuneCountInString(name) > maxRunes || !utf8.ValidString(name) {
		return false
	}

	for _, r := range name {
		if r == '/' || unicode.IsControl(r) {
			return false
		}
	}

	return true
}

var layerColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// NormalizeLayerColor lower-cases a "#rrggbb" color, or returns
// ErrMapLayerColorInvalid.
func NormalizeLayerColor(color string) (string, error) {
	if !layerColorPattern.MatchString(color) {
		return "", ErrMapLayerColorInvalid
	}

	return strings.ToLower(color), nil
}
