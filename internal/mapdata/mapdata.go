// Package mapdata changes a map's Postgres rows and its tile files together, so
// the REST handlers and the sync worker agree on the order of the two steps and
// on what a failure of the second means. Authorization, audit entries and
// change events stay with the caller.
package mapdata

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/tilearchive"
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

var (
	_ MapDeleter     = (*postgres.Store)(nil)
	_ VersionDeleter = (*postgres.Store)(nil)
)

// Delete deletes map id's rows, then its files. If the rows are already gone
// (domain.ErrMapNotFound), the files are still removed, cleaning up after a run
// that failed in between, and the error is still returned. Any other row
// failure leaves the files alone.
func Delete(ctx context.Context, st MapDeleter, dataRoot string, id uuid.UUID) error {
	err := st.DeleteMap(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrMapNotFound) {
		return err
	}

	if ferr := tilearchive.RemoveMapFiles(dataRoot, id); ferr != nil {
		err = errors.Join(err, fmt.Errorf("%w: %w", ErrFilesLeft, ferr))
	}

	return err
}

// DeleteVersion deletes a version's rows (returning
// postgres.Store.DeleteMapVersion's errors unchanged), then its tiles and archive.
func DeleteVersion(ctx context.Context, st VersionDeleter, dataRoot string, mapID uuid.UUID, version string) error {
	if err := st.DeleteMapVersion(ctx, mapID, version); err != nil {
		return err
	}

	errs := []error{os.RemoveAll(tilearchive.MapVersionDir(dataRoot, mapID, version))}

	if err := os.Remove(tilearchive.MapVersionArchivePath(dataRoot, mapID, version)); !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, err)
	}

	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrFilesLeft, err)
	}

	return nil
}
