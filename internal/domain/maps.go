package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrMapNotFound reports a missing map.
var ErrMapNotFound = errors.New("map not found")

// ErrMapVersionNotFound reports a missing map version.
var ErrMapVersionNotFound = errors.New("map version not found")

// ErrMapVersionCurrent refuses deleting a map's current version.
var ErrMapVersionCurrent = errors.New("version is the map's current version")

// ErrMapVersionSynced refuses deleting a version of a synced map.
var ErrMapVersionSynced = errors.New("map is synced from a remote")

// MapRecord is a map.
type MapRecord struct {
	UUID           uuid.UUID `json:"uuid" db:"uuid"`
	Name           string    `json:"name" db:"name"`
	Description    string    `json:"description" db:"description"`
	CurrentVersion string    `json:"currentVersion" db:"current_version"`
	// LastVersion includes deleted versions, so a number is never reused: tiles
	// are cached immutably for a year, so a reused number would keep showing
	// the deleted version's tiles.
	LastVersion      int  `json:"-" db:"last_version"`
	VisibleToAll     bool `json:"visibleToAll" db:"visible_to_all"`
	AnonymousAllowed bool `json:"anonymousAllowed" db:"anonymous_allowed"`
	// AddressSyncEnabled pushes the current version's geo objects to the
	// configured address server (see package addresssync).
	AddressSyncEnabled bool      `json:"addressSyncEnabled" db:"address_sync_enabled"`
	CreatedAt          time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt          time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy          string    `json:"createdBy" db:"created_by"`
	UpdatedBy          string    `json:"updatedBy" db:"updated_by"`
	OwnerID            int64     `json:"-" db:"owner_id"`
	// SyncRemoteID is nil for a local map. A synced map is read-only apart from
	// its permissions and owner, since every sync would overwrite other
	// changes.
	SyncRemoteID *uuid.UUID `json:"syncRemoteId,omitempty" db:"sync_remote_id"`
	// SyncRemoteName is the sync remote's name, read through mapSelect.
	SyncRemoteName string `json:"syncRemoteName,omitempty" db:"sync_remote_name"`
	// Owner can do everything with the map regardless of grants. It starts out
	// as CreatedBy but can be transferred. It is stored as owner_id and read
	// through mapSelect.
	Owner string `json:"owner" db:"owner"`
}

// NewMap holds the fields of a map for CreateMap.
type NewMap struct {
	Name             string
	Description      string
	CurrentVersion   string
	VisibleToAll     bool
	AnonymousAllowed bool
	// CreatedBy becomes the map's creator and owner.
	CreatedBy string
}

// MapFilter filters ListMaps; its zero value matches every map the caller
// may see.
type MapFilter struct {
	Name             string // substring, case-insensitive
	CreatedBy        string // exact match
	VisibleToAll     *bool
	AnonymousAllowed *bool
}

// MapUpdate holds the editable fields of a map for UpdateMap.
type MapUpdate struct {
	Name             string
	Description      string
	CurrentVersion   string
	VisibleToAll     bool
	AnonymousAllowed bool
	// AddressSyncEnabled is left unchanged when nil.
	AddressSyncEnabled *bool
	UpdatedBy          string
}

// MapVersionRecord is one version in a map's history.
type MapVersionRecord struct {
	Version   string    `json:"version" db:"version"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	// Bounds is nil until computed.
	Bounds *MapVersionBounds `json:"bounds,omitempty" db:"bounds"`
}
