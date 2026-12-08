package domain

import (
	"errors"

	"github.com/google/uuid"
)

// ErrMapCopyStale reports a version deleted after the caller chose it.
var ErrMapCopyStale = errors.New("a version disappeared while copying the map")

// MapCopy describes one CopyMap call.
type MapCopy struct {
	// The copy is always a local map, even if the source is synced.
	SourceID uuid.UUID
	// The caller picks NewID so it can put the version files in place before
	// the rows are inserted.
	NewID uuid.UUID
	Name  string
	// Versions are copied with everything attached to them. The caller must
	// pass only versions the actor may see.
	Versions []string
	// Permissions copies the per-user and per-group grants too.
	Permissions bool
	// Actor creates and owns the copy.
	Actor string
}
