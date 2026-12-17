package tilearchive

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// stagingPrefix starts the names of ExtractArchive's staging directories and
// of the archives staged next to them (<staging dir>.zip).
const stagingPrefix = ".upload-"

// RemoveStaleStaging removes the staging directories and archives under each
// map directory last modified before cutoff, which an upload or sync left
// behind when the server stopped mid-way; a running one stages for minutes,
// not hours. It returns how many it removed, and keeps going after a failure.
func RemoveStaleStaging(dataRoot string, cutoff time.Time) (int, error) {
	maps, err := os.ReadDir(dataRoot)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("read data root: %w", err)
	}

	var (
		removed int
		errs    []error
	)

	for _, m := range maps {
		if !m.IsDir() || m.Name() == archivesDirName || m.Name() == uploadsDirName {
			continue
		}

		n, err := removeStaleStagingIn(filepath.Join(dataRoot, m.Name()), cutoff)
		removed += n

		errs = append(errs, err)
	}

	return removed, errors.Join(errs...)
}

func removeStaleStagingIn(mapDir string, cutoff time.Time) (int, error) {
	entries, err := os.ReadDir(mapDir)
	if err != nil {
		return 0, fmt.Errorf("read map dir: %w", err)
	}

	var (
		removed int
		errs    []error
	)

	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), stagingPrefix) {
			continue
		}

		info, err := e.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			errs = append(errs, fmt.Errorf("stat %s: %w", e.Name(), err))
			continue
		}

		if !info.ModTime().Before(cutoff) {
			continue
		}

		if err := os.RemoveAll(filepath.Join(mapDir, e.Name())); err != nil {
			errs = append(errs, fmt.Errorf("remove %s: %w", e.Name(), err))
			continue
		}

		removed++
	}

	return removed, errors.Join(errs...)
}
