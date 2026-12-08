package tilearchive

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// WriteVersionArchive zips versionDir's regular files into archivePath, built
// once per version so the download endpoints serve a finished file with Range
// support instead of re-zipping thousands of tiles. It is written to a
// temporary file with mode set and renamed into place, so a reader never sees a
// truncated archive or other permissions, and a crash leaves no archive for
// EnsureTileIndexes to rebuild.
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

// addDirToZip skips symlinks and other special files, as CopyDir does. PNGs are
// stored rather than deflated, since they're already compressed.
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

// CopyArchive copies src to dst, which must not exist, with mode. CopyFile
// always creates 0600, which suits tiles.
func CopyArchive(src, dst string, mode fs.FileMode) error {
	if err := CopyFile(src, dst); err != nil {
		return err
	}

	if err := os.Chmod(dst, mode); err != nil {
		return fmt.Errorf("set archive mode: %w", err)
	}

	return nil
}

// ensureVersionArchive also fixes an existing archive's mode, so a changed
// ArchivePerms.File reaches older archives.
func ensureVersionArchive(versionDir, archivePath string, mode fs.FileMode) error {
	info, err := os.Stat(archivePath)
	if err == nil {
		if info.Mode().Perm() == mode {
			return nil
		}

		slog.Info("setting mode of version archive", "path", archivePath, "mode", fmt.Sprintf("%#o", mode))

		if err := os.Chmod(archivePath, mode); err != nil {
			return fmt.Errorf("set mode of %s: %w", archivePath, err)
		}

		return nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", archivePath, err)
	}

	slog.Info("backfilling missing version archive", "path", archivePath)

	return WriteVersionArchive(versionDir, archivePath, mode)
}
