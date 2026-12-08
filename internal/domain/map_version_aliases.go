package domain

import (
	"errors"
	"time"
)

// ErrMapVersionAliasInvalid reports a map or version that doesn't exist.
var ErrMapVersionAliasInvalid = errors.New("map or version does not exist")

// ErrMapVersionAliasNotFound reports a missing alias.
var ErrMapVersionAliasNotFound = errors.New("alias not found")

// MapVersionAlias names a version (e.g. "stable" -> "7") so a {version} path
// segment can resolve to it.
type MapVersionAlias struct {
	Alias     string    `json:"alias" db:"alias"`
	Version   string    `json:"version" db:"version"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	UpdatedBy string    `json:"updatedBy" db:"updated_by"`
}
