package domain

import (
	"errors"

	"github.com/google/uuid"
)

// SyncedMap holds the fields of a mirrored map for UpsertSyncedMap.
type SyncedMap struct {
	// ID is the map's UUID on the remote.
	ID               uuid.UUID
	Name             string
	Description      string
	VisibleToAll     bool
	AnonymousAllowed bool
	SyncRemoteID     uuid.UUID
	// Actor is recorded as updated_by, and as created_by and owner on insert.
	Actor string
}

// ErrSyncedVersionNotRecorded keeps current_version from pointing at a version
// that isn't synced.
var ErrSyncedVersionNotRecorded = errors.New("version not recorded locally")
