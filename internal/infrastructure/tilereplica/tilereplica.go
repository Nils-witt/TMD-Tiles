// Package tilereplica gets the map versions' archives from the cloud to its
// read-only caches. The rows travel in tmd-kit's replica log; Recorder adds
// each archive's digest to them at the cloud, and Sync gets the archives by it
// at a cache, from the cloud or another cache, and extracts them.
package tilereplica

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

// recordInterval is how soon a new version's archive is offered to the
// caches.
const recordInterval = time.Minute

// Index is what the database knows of the archives; postgres.Store
// implements it.
type Index interface {
	ListMapVersionArchives(ctx context.Context) ([]domain.MapVersionArchive, error)
	FindMapVersionArchives(ctx context.Context, sha256 string) ([]domain.MapVersionArchive, error)
	SetMapVersionArchive(ctx context.Context, a domain.MapVersionArchive) error
}

// Recorder hashes the archives of the cloud.
type Recorder struct {
	Index    Index
	DataRoot string
}

// Run records new and rebuilt archives until ctx is done.
func (r Recorder) Run(ctx context.Context) {
	ticker := time.NewTicker(recordInterval)
	defer ticker.Stop()

	for {
		if err := r.Record(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "recording map version archives failed", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Record hashes every archive that is new or was rebuilt since the last time.
func (r Recorder) Record(ctx context.Context) error {
	archives, err := r.Index.ListMapVersionArchives(ctx)
	if err != nil {
		return err
	}

	var errs []error

	for _, a := range archives {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err := r.record(ctx, a); err != nil {
			errs = append(errs, fmt.Errorf("map %s version %s: %w", a.MapUUID, a.Version, err))
		}
	}

	return errors.Join(errs...)
}

func (r Recorder) record(ctx context.Context, a domain.MapVersionArchive) error {
	path := tilearchive.MapVersionArchivePath(r.DataRoot, a.MapUUID, a.Version)

	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		// Being stored or rebuilt, or deleted: a later pass sees which.
		return nil
	}

	if err != nil {
		return err
	}

	// The database keeps microseconds.
	modified := info.ModTime().Truncate(time.Microsecond)
	if a.SHA256 != "" && a.Size == info.Size() && a.ModifiedAt.Equal(modified) {
		return nil
	}

	if a.SHA256, err = hashFile(path); err != nil {
		return err
	}

	a.Size, a.ModifiedAt = info.Size(), modified

	return r.Index.SetMapVersionArchive(ctx, a)
}

// Open returns the archive with a digest, for the caches
// (instance.Options.Files).
func (r Recorder) Open(ctx context.Context, digest string) (io.ReadSeekCloser, error) {
	return openArchive(ctx, r.Index, r.DataRoot, digest, func(domain.MapVersionArchive) bool { return true })
}

func openArchive(ctx context.Context, index Index, dataRoot, digest string, usable func(domain.MapVersionArchive) bool) (io.ReadSeekCloser, error) {
	archives, err := index.FindMapVersionArchives(ctx, digest)
	if err != nil {
		return nil, err
	}

	for _, a := range archives {
		if !usable(a) {
			continue
		}

		f, err := os.Open(tilearchive.MapVersionArchivePath(dataRoot, a.MapUUID, a.Version))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return nil, err
		}

		return f, nil
	}

	return nil, fmt.Errorf("archive %s: %w", digest, fs.ErrNotExist)
}

func hashFile(path string) (digest string, err error) {
	f, err := os.Open(path) //nolint:gosec // G304: an archive under the server data root, not user input
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}
