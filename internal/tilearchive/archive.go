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
// EnsureTileIndexes, rebuilds it) rather than corrupt. The archive gets
// mode (see ArchivePerms.File) before that rename, so it never appears with
// different permissions.
func WriteVersionArchive(versionDir, archivePath string, mode fs.FileMode) (err error) {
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

	if err := tmp.Chmod(mode); err != nil {
		return fmt.Errorf("set archive mode: %w", err)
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

// CopyArchive copies the version archive src to dst, which must not exist
// yet, and gives the copy mode (see ArchivePerms.File). It's CopyFile for
// archives: CopyFile itself always creates 0600, which is right for the
// tiles it copies too.
func CopyArchive(src, dst string, mode fs.FileMode) error {
	if err := CopyFile(src, dst); err != nil {
		return err
	}

	if err := os.Chmod(dst, mode); err != nil {
		return fmt.Errorf("set archive mode: %w", err)
	}

	return nil
}

// ensureVersionArchive builds versionDir's archive at archivePath if it
// doesn't exist yet, or gives an existing one mode if it has other
// permissions, so a changed ArchivePerms.File also reaches the archives
// stored before the change. See EnsureTileIndexes.
func ensureVersionArchive(versionDir, archivePath string, mode fs.FileMode) error {
	info, err := os.Stat(archivePath)
	if err == nil {
		if info.Mode().Perm() == mode {
			return nil
		}

		log.Printf("setting mode of version archive %s to %#o", archivePath, mode)

		if err := os.Chmod(archivePath, mode); err != nil {
			return fmt.Errorf("set mode of %s: %w", archivePath, err)
		}

		return nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", archivePath, err)
	}

	log.Printf("backfilling missing version archive %s", archivePath)

	return WriteVersionArchive(versionDir, archivePath, mode)
}
