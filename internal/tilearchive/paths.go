// Package tilearchive implements zip/tar archive extraction (with zip-slip
// protection) and tile-index maintenance for map version tile pyramids. It's
// shared by the HTTP upload handler (internal/webserver) and the
// server-to-server sync puller (internal/sync), neither of which should
// depend on the other.
package tilearchive

import (
	"errors"
	"fmt"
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
