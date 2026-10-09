package tilearchive

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// WriteVersionArchive zips every regular file under versionDir (the tile
// pyramid plus index.json) into archivePath, with entry names relative to
// versionDir. It's built once when a version is stored so the archive and
// download endpoints can serve a finished file (with Range support) instead
// of re-zipping thousands of tiles on every request.
//
// archivePath's directory is created if needed. The zip is written to a
// temporary file next to archivePath and renamed into place only once
// complete, so a reader never sees a truncated archive and a crash
// mid-write leaves archivePath absent (and the startup backfill,
// EnsureTileIndexes, rebuilds it) rather than corrupt.
func WriteVersionArchive(versionDir, archivePath string) (err error) {
	if err := os.MkdirAll(filepath.Dir(archivePath), 0o750); err != nil {
		return fmt.Errorf("create archive dir: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(archivePath), ".archive-*.zip")
	if err != nil {
		return fmt.Errorf("create archive: %w", err)
	}

	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()

	zw := zip.NewWriter(tmp)

	if err := addDirToZip(zw, versionDir); err != nil {
		return fmt.Errorf("write archive: %w", err)
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("finish archive: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close archive: %w", err)
	}

	if err := os.Rename(tmp.Name(), archivePath); err != nil {
		return fmt.Errorf("store archive: %w", err)
	}

	return nil
}

// addDirToZip adds every regular file under dir to zw. Symlinks and other
// special files are skipped, as in CopyDir. PNG tiles are stored rather than
// deflated: they're already compressed, so deflating them again only costs
// CPU for no size gain.
func addDirToZip(zw *zip.Writer, dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}

		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		method := zip.Deflate
		if strings.HasSuffix(rel, ".png") {
			method = zip.Store
		}

		fw, err := zw.CreateHeader(&zip.FileHeader{Name: filepath.ToSlash(rel), Method: method})
		if err != nil {
			return err
		}

		f, err := os.Open(path) //nolint:gosec // G304: path comes from WalkDir over a version directory under the server data root, not user input
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()

		_, err = io.Copy(fw, f)

		return err
	})
}

// ensureVersionArchive builds versionDir's archive at archivePath if it
// doesn't exist yet. See EnsureTileIndexes.
func ensureVersionArchive(versionDir, archivePath string) error {
	_, err := os.Stat(archivePath)
	if err == nil {
		return nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", archivePath, err)
	}

	log.Printf("backfilling missing version archive %s", archivePath)

	return WriteVersionArchive(versionDir, archivePath)
}
