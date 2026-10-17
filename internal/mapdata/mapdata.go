// Package mapdata changes a map's data where it lives in two places at once:
// its rows in Postgres and its tile files under the data root (see package
// tilearchive). Doing that in one place keeps the order of the two steps,
// and what a failure of the second one means, the same for every caller:
// the REST handlers acting for a user, and the sync worker acting for this
// server. Authorization, audit entries and change events stay with the
// caller, since they depend on who is acting.
package mapdata

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
)

// ErrFilesLeft reports that rows were deleted but some of their files on
// disk weren't. The deletion itself has taken effect: leftover files only
// waste disk space, since nothing serves files of a map or version that has
// no rows. Callers log it rather than fail.
var ErrFilesLeft = errors.New("files left on disk")

// MapDeleter deletes a map's rows; *store.Store is one.
type MapDeleter interface {
	DeleteMap(ctx context.Context, id uuid.UUID) error
}

// VersionDeleter deletes a map version's rows; *store.Store is one.
type VersionDeleter interface {
	DeleteMapVersion(ctx context.Context, mapID uuid.UUID, version string) error
}

var (
	_ MapDeleter     = (*store.Store)(nil)
	_ VersionDeleter = (*store.Store)(nil)
)

// Delete deletes map id: its rows first, so the map is gone the moment that
// succeeds, then its files. A map whose rows are already gone
// (store.ErrMapNotFound) still has its files removed, which is how a
// previous run that failed between the two steps gets cleaned up; the error
// is still returned so callers can tell. Any other failure to delete the
// rows leaves the files alone. If the rows are gone but files remain, the
// error matches ErrFilesLeft.
func Delete(ctx context.Context, st MapDeleter, dataRoot string, id uuid.UUID) error {
	err := st.DeleteMap(ctx, id)
	if err != nil && !errors.Is(err, store.ErrMapNotFound) {
		return err
	}

	if ferr := tilearchive.RemoveMapFiles(dataRoot, id); ferr != nil {
		err = errors.Join(err, fmt.Errorf("%w: %w", ErrFilesLeft, ferr))
	}

	return err
}

// DeleteVersion deletes version of map mapID: its rows (see
// store.Store.DeleteMapVersion, whose errors it returns unchanged), then its
// extracted tiles and its archive. If the rows are gone but files remain,
// the error matches ErrFilesLeft.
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
