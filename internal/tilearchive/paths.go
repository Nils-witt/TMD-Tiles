// Package tilearchive implements zip/tar archive extraction (with zip-slip
// protection) and tile-index maintenance for map version tile pyramids. It's
// shared by the HTTP upload handler (internal/webserver) and the
// server-to-server sync puller (internal/sync), neither of which should
// depend on the other.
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
)

// NumericSegmentRE matches a purely numeric path segment: a real map version
// identifier (see store.IncrementMapVersion, which always assigns
// stringified positive integers) or a z/x/y tile-pyramid directory name.
var NumericSegmentRE = regexp.MustCompile(`^[0-9]+$`)

// MapDir returns a map's storage directory under dataRoot.
func MapDir(dataRoot string, id uuid.UUID) string {
	return filepath.Join(dataRoot, id.String())
}

// MapVersionDir returns a specific version's extracted-tiles directory under dataRoot.
func MapVersionDir(dataRoot string, id uuid.UUID, version string) string {
	return filepath.Join(MapDir(dataRoot, id), version)
}

// archivesDirName is the directory under dataRoot holding every version
// archive. It can't collide with a map directory, which is always named by
// a UUID.
const archivesDirName = "archives"

// ArchivesDir returns the directory holding every map version's pre-built
// zip (see MapVersionArchivePath). It may not exist yet: whoever writes the
// first archive into it creates it.
func ArchivesDir(dataRoot string) string {
	return filepath.Join(dataRoot, archivesDirName)
}

// ArchivePerms are the permissions of the version archives in ArchivesDir:
// File for each archive and Dir for ArchivesDir itself. Only the server
// itself has to read the archives, since it serves them through the
// archive and download endpoints. Looser permissions only matter for
// another local user, such as a backup job or a web server that serves the
// zips directly, so that has to be configured explicitly. Only the
// permission bits (fs.ModePerm) are meant to be set.
type ArchivePerms struct {
	File fs.FileMode
	Dir  fs.FileMode
}

// DefaultArchivePerms keeps the archives private to the server's own user,
// matching the extracted tiles next to them.
var DefaultArchivePerms = ArchivePerms{File: 0o600, Dir: 0o750}

// EnsureArchivesDir creates ArchivesDir if it doesn't exist yet and gives it
// mode (see ArchivePerms.Dir). The explicit chmod is needed because
// os.MkdirAll's mode is masked by the umask and an existing directory is
// left as it is.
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

// MapVersionArchivePath returns where a version's pre-built zip (see
// WriteVersionArchive) is stored: <data-root>/archives/<map uuid>_<version>.zip,
// outside the map's own directory. Inside the version directory, the raw tile-file route would serve it (anonymously,
// for an anonymous map) and the archive would end up zipping itself.
// Because it lives outside the map directory, removing a map's files has to
// go through RemoveMapFiles rather than removing MapDir alone.
func MapVersionArchivePath(dataRoot string, id uuid.UUID, version string) string {
	return versionArchivePath(dataRoot, id.String(), version)
}

// versionArchivePath is MapVersionArchivePath for a map directory name that
// hasn't been parsed as a UUID (see ensureOverlayTileIndexes).
func versionArchivePath(dataRoot, mapName, version string) string {
	return filepath.Join(ArchivesDir(dataRoot), mapName+"_"+version+".zip")
}

// RemoveMapFiles removes everything stored on disk for a map: its directory
// of extracted versions and every one of its version archives in ArchivesDir.
// It keeps going after a failure so as much as possible is removed, and
// returns all the errors joined.
func RemoveMapFiles(dataRoot string, id uuid.UUID) error {
	errs := []error{os.RemoveAll(MapDir(dataRoot, id))}

	archivesDir := ArchivesDir(dataRoot)

	entries, err := os.ReadDir(archivesDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, fmt.Errorf("read archives dir: %w", err))
	}

	// Matched by name rather than filepath.Glob, which would misread glob
	// metacharacters in dataRoot itself.
	prefix := id.String() + "_"

	for _, e := range entries {
		name := e.Name()
		if e.Type().IsRegular() && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".zip") {
			errs = append(errs, os.Remove(filepath.Join(archivesDir, name)))
		}
	}

	return errors.Join(errs...)
}
