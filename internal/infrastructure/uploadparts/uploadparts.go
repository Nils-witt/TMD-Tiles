// Package uploadparts keeps the part files of resumable uploads, one per
// upload session, under <data-root>/uploads/<session id>.part. The database
// row of a session says how many bytes of its part file are valid; this
// package only ever trusts bytes up to that offset.
package uploadparts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

const partSuffix = ".part"

// ErrDataLost reports a part file that is missing or shorter than the data
// the session recorded, e.g. after the data root was restored from a backup.
// The upload can't resume; it has to start over.
var ErrDataLost = errors.New("upload data lost")

// Path is the part file of session id.
func Path(dataRoot string, id uuid.UUID) string {
	return filepath.Join(tilearchive.UploadsDir(dataRoot), id.String()+partSuffix)
}

// Create makes session id's empty part file, failing if it already exists.
func Create(dataRoot string, id uuid.UUID) error {
	if err := os.MkdirAll(tilearchive.UploadsDir(dataRoot), 0o750); err != nil {
		return fmt.Errorf("create uploads dir: %w", err)
	}

	f, err := os.OpenFile(Path(dataRoot, id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create part file: %w", err)
	}

	if err := f.Close(); err != nil {
		return fmt.Errorf("create part file: %w", err)
	}

	return nil
}

// WriteChunk stores r at offset of session id's part file and returns the new
// end of its data. Anything past offset, such as the rest of a chunk an
// earlier request didn't finish, is dropped first. The data is synced to disk
// before WriteChunk returns, so the caller may record the new offset. On an
// error nothing past offset is kept: a chunk is stored whole or not at all.
func WriteChunk(dataRoot string, id uuid.UUID, offset int64, r io.Reader) (int64, error) {
	f, err := os.OpenFile(Path(dataRoot, id), os.O_WRONLY, 0)
	if errors.Is(err, os.ErrNotExist) {
		return 0, ErrDataLost
	}

	if err != nil {
		return 0, fmt.Errorf("open part file: %w", err)
	}

	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return 0, fmt.Errorf("stat part file: %w", err)
	}

	if info.Size() < offset {
		return 0, ErrDataLost
	}

	end, err := writeAt(f, offset, r)
	if err != nil {
		// Best effort: a later chunk truncates to its offset again anyway.
		_ = f.Truncate(offset)

		return 0, err
	}

	if err := f.Close(); err != nil {
		return 0, fmt.Errorf("close part file: %w", err)
	}

	return end, nil
}

func writeAt(f *os.File, offset int64, r io.Reader) (int64, error) {
	if err := f.Truncate(offset); err != nil {
		return 0, fmt.Errorf("truncate part file: %w", err)
	}

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return 0, fmt.Errorf("seek part file: %w", err)
	}

	n, err := io.Copy(f, r)
	if err != nil {
		return 0, fmt.Errorf("write chunk: %w", err)
	}

	if err := f.Sync(); err != nil {
		return 0, fmt.Errorf("sync part file: %w", err)
	}

	return offset + n, nil
}

// SHA256 returns the lowercase hex SHA-256 of session id's part file, or
// ErrDataLost if it is missing or its size isn't size.
func SHA256(dataRoot string, id uuid.UUID, size int64) (string, error) {
	f, err := os.Open(Path(dataRoot, id))
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrDataLost
	}

	if err != nil {
		return "", fmt.Errorf("open part file: %w", err)
	}

	defer func() { _ = f.Close() }()

	h := sha256.New()

	n, err := io.Copy(h, f)
	if err != nil {
		return "", fmt.Errorf("hash part file: %w", err)
	}

	if n != size {
		return "", ErrDataLost
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// Remove deletes session id's part file; a missing one is not an error.
func Remove(dataRoot string, id uuid.UUID) error {
	if err := os.Remove(Path(dataRoot, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove part file: %w", err)
	}

	return nil
}

// RemoveOrphans deletes every file in the uploads directory that isn't the
// part file of a session known lists. It lists the directory before calling
// known: a session's row is inserted before its part file is created, so any
// part file listed belongs to a row known already sees. It returns how many
// files it removed, and keeps going after a failure.
func RemoveOrphans(dataRoot string, known func() (map[uuid.UUID]bool, error)) (int, error) {
	entries, err := os.ReadDir(tilearchive.UploadsDir(dataRoot))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("read uploads dir: %w", err)
	}

	if len(entries) == 0 {
		return 0, nil
	}

	ids, err := known()
	if err != nil {
		return 0, err
	}

	var (
		removed int
		errs    []error
	)

	for _, e := range entries {
		if id, ok := partID(e.Name()); ok && ids[id] {
			continue
		}

		if err := os.RemoveAll(filepath.Join(tilearchive.UploadsDir(dataRoot), e.Name())); err != nil {
			errs = append(errs, fmt.Errorf("remove %s: %w", e.Name(), err))
			continue
		}

		removed++
	}

	return removed, errors.Join(errs...)
}

func partID(name string) (uuid.UUID, bool) {
	base, ok := strings.CutSuffix(name, partSuffix)
	if !ok {
		return uuid.UUID{}, false
	}

	id, err := uuid.Parse(base)
	if err != nil || id.String() != base {
		return uuid.UUID{}, false
	}

	return id, true
}
