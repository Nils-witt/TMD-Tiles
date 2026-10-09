package tilearchive

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// CopyDir recursively copies the directory src to dst, which must not exist
// yet. Only directories and regular files are copied: symlinks and other
// special files are skipped, since a version directory only ever holds
// extracted tiles and the tile index (see ExtractArchive), so anything else
// has no business being duplicated. It checks ctx between files, so a large
// copy stops early once the caller gives up. On error, whatever was copied
// so far is left in place; removing it is the caller's job.
func CopyDir(ctx context.Context, src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}

		target := filepath.Join(dst, rel)

		switch {
		case d.IsDir():
			return os.Mkdir(target, 0o750)
		case d.Type().IsRegular():
			return CopyFile(path, target)
		default:
			return nil
		}
	})
}

// CopyFile copies the regular file src to dst, which must not exist yet.
func CopyFile(src, dst string) (err error) {
	in, err := os.Open(src) //nolint:gosec // G304: src is inside a map version directory under the server data root, never request input
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: dst is inside the copy's own directory under the server data root, never request input
	if err != nil {
		return err
	}

	defer func() {
		if cerr := out.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("close %s: %w", dst, cerr)
		}
	}()

	_, err = io.Copy(out, in)

	return err
}
