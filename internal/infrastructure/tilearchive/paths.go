// Package tilearchive extracts, indexes and archives map version tile pyramids
// on disk, shared by the upload handler and the sync worker.
package tilearchive

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/usecase/mapdata"
)

// NumericSegmentRE matches a version number or a z/x/y directory name.
var NumericSegmentRE = regexp.MustCompile(`^[0-9]+$`)

// MapDir returns a map's storage directory.
func MapDir(dataRoot string, id uuid.UUID) string {
	return filepath.Join(dataRoot, id.String())
}

// MapVersionDir returns a version's extracted tiles directory.
func MapVersionDir(dataRoot string, id uuid.UUID, version string) string {
	return filepath.Join(MapDir(dataRoot, id), version)
}

// archivesDirName can't collide with a map directory, which is named by a UUID.
const archivesDirName = "archives"

// ArchivesDir holds every version archive. Whoever writes the first archive
// creates it.
func ArchivesDir(dataRoot string) string {
	return filepath.Join(dataRoot, archivesDirName)
}

// uploadsDirName can't collide with a map directory either.
const uploadsDirName = "uploads"

// UploadsDir holds the part files of resumable uploads (uploadparts), on the
// data root's filesystem so that extracting one stages next to its map.
func UploadsDir(dataRoot string) string {
	return filepath.Join(dataRoot, uploadsDirName)
}

// ArchivePerms are the permission bits of the archives (File) and ArchivesDir
// (Dir). Only the server reads them, so looser permissions, e.g. for a backup
// job, must be configured explicitly.
type ArchivePerms struct {
	File fs.FileMode
	Dir  fs.FileMode
}

// DefaultArchivePerms keep the archives private, like the tiles.
var DefaultArchivePerms = ArchivePerms{File: 0o600, Dir: 0o750}

// EnsureArchivesDir chmods explicitly, since os.MkdirAll's mode is masked by
// the umask and leaves an existing directory alone.
func EnsureArchivesDir(dataRoot string, mode fs.FileMode) error {
	dir := ArchivesDir(dataRoot)

	if err := os.MkdirAll(dir, mode); err != nil {
		return fmt.Errorf("create archives dir: %w", err)
	}

	if err := os.Chmod(dir, mode); err != nil {
		return fmt.Errorf("set archives dir mode: %w", err)
	}

	return nil
}

// MapVersionArchivePath is <data-root>/archives/<map uuid>_<version>.zip.
// Inside the version directory, the tile-file route would serve it, possibly
// anonymously, and the archive would zip itself. That's why removing a map's
// files must go through RemoveMapFiles.
func MapVersionArchivePath(dataRoot string, id uuid.UUID, version string) string {
	return versionArchivePath(dataRoot, id.String(), version)
}

// versionArchivePath takes a map directory name not parsed as a UUID.
func versionArchivePath(dataRoot, mapName, version string) string {
	return filepath.Join(ArchivesDir(dataRoot), mapName+"_"+version+".zip")
}

// RemoveMapFiles removes a map's directory and its archives. It keeps going
// after a failure and returns all errors joined.
func RemoveMapFiles(dataRoot string, id uuid.UUID) error {
	errs := []error{os.RemoveAll(MapDir(dataRoot, id))}

	archivesDir := ArchivesDir(dataRoot)

	entries, err := os.ReadDir(archivesDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, fmt.Errorf("read archives dir: %w", err))
	}

	// Not filepath.Glob, which would misread metacharacters in dataRoot.
	prefix := id.String() + "_"

	for _, e := range entries {
		name := e.Name()
		if e.Type().IsRegular() && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".zip") {
			errs = append(errs, os.Remove(filepath.Join(archivesDir, name)))
		}
	}

	return errors.Join(errs...)
}

// DataRoot is the data root as a value, so it can stand in for the tile
// files where a use case asks for them (mapdata.Files).
type DataRoot string

var _ mapdata.Files = DataRoot("")

// RemoveMapFiles is RemoveMapFiles under root.
func (root DataRoot) RemoveMapFiles(id uuid.UUID) error {
	return RemoveMapFiles(string(root), id)
}

// RemoveVersionFiles removes a version's tiles and its archive, which may
// not exist. Like RemoveMapFiles it keeps going after a failure and returns
// all errors joined.
func (root DataRoot) RemoveVersionFiles(mapID uuid.UUID, version string) error {
	errs := []error{os.RemoveAll(MapVersionDir(string(root), mapID, version))}

	if err := os.Remove(MapVersionArchivePath(string(root), mapID, version)); !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}
