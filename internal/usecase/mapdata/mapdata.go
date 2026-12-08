// Package mapdata changes a map's Postgres rows and its tile files together, so
// the REST handlers and the sync worker agree on the order of the two steps and
// on what a failure of the second means. Authorization, audit entries and
// change events stay with the caller.
package mapdata

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// ErrFilesLeft reports that rows were deleted but some files weren't. The
// deletion has taken effect, since nothing serves files without rows, so
// callers log it rather than fail.
var ErrFilesLeft = errors.New("files left on disk")

// MapDeleter deletes a map's rows.
type MapDeleter interface {
	DeleteMap(ctx context.Context, id uuid.UUID) error
}

// VersionDeleter deletes a map version's rows.
type VersionDeleter interface {
	DeleteMapVersion(ctx context.Context, mapID uuid.UUID, version string) error
}

// Files removes tile files; tilearchive.DataRoot implements it. Both methods
// keep going after a failure and return all errors joined.
type Files interface {
	// RemoveMapFiles removes a map's directory and its archives.
	RemoveMapFiles(id uuid.UUID) error
	// RemoveVersionFiles removes a version's tiles and its archive, which may
	// not exist.
	RemoveVersionFiles(mapID uuid.UUID, version string) error
}

// Delete deletes map id's rows, then its files. If the rows are already gone
// (domain.ErrMapNotFound), the files are still removed, cleaning up after a run
// that failed in between, and the error is still returned. Any other row
// failure leaves the files alone.
func Delete(ctx context.Context, st MapDeleter, files Files, id uuid.UUID) error {
	err := st.DeleteMap(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrMapNotFound) {
		return err
	}

	if ferr := files.RemoveMapFiles(id); ferr != nil {
		err = errors.Join(err, fmt.Errorf("%w: %w", ErrFilesLeft, ferr))
	}

	return err
}

// DeleteVersion deletes a version's rows (returning st's errors unchanged),
// then its tiles and archive.
func DeleteVersion(ctx context.Context, st VersionDeleter, files Files, mapID uuid.UUID, version string) error {
	if err := st.DeleteMapVersion(ctx, mapID, version); err != nil {
		return err
	}

	if err := files.RemoveVersionFiles(mapID, version); err != nil {
		return fmt.Errorf("%w: %w", ErrFilesLeft, err)
	}

	return nil
}
