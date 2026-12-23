package domain

import (
	"time"

	"github.com/google/uuid"
)

// MapVersionArchive is a version's archive file.
type MapVersionArchive struct {
	MapUUID uuid.UUID `db:"map_uuid"`
	Version string    `db:"version"`
	// SHA256 is the file's digest in lowercase hex; empty until it has been
	// hashed.
	SHA256 string `db:"sha256"`
	// Size and ModifiedAt are the file's when it was hashed.
	Size       int64     `db:"size"`
	ModifiedAt time.Time `db:"modified_at"`
}
