package tilereplica

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-kit/replica"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

const (
	// syncRetry is how soon a pass that left archives missing is repeated.
	syncRetry = time.Minute
	// syncSlowRetry is the same after a slow link: the changes of all the
	// services come first there.
	syncSlowRetry = 10 * time.Minute
	// syncRecheck is how often a complete cache is checked anyway.
	syncRecheck = time.Hour
	// rateWindow is how long a download may be slower than SyncDeps.MinRate.
	rateWindow = 30 * time.Second

	partSuffix = ".part"
	// digestSuffix ends the files next to the archives that name the digest
	// of a complete version. Only versions with one are Sync's to delete.
	digestSuffix = ".sha256"
)

// errSlow ends a download below SyncDeps.MinRate.
var errSlow = errors.New("the link is slow")

// Remote is an instance to get archives from.
type Remote struct {
	Name string
	// Download is replica.Client's: it continues after what dst holds, and
	// an error wrapping replica.ErrGone means that the instance does not
	// have the archive.
	Download func(ctx context.Context, digest string, dst *os.File) error
}

// SyncDeps are the dependencies of a Sync.
type SyncDeps struct {
	Index    Index
	DataRoot string
	Perms    tilearchive.ArchivePerms
	// Remotes returns the instances to ask, in this order.
	Remotes func(ctx context.Context) ([]Remote, error)
	// HasData reports whether the database holds the cloud's rows. Without
	// them every version would look deleted.
	HasData func(ctx context.Context) bool
	// MinRate is the bytes per second below which a download gives way to
	// the services' changes; 0 never does.
	MinRate int64
}

// Sync gets a read-only cache the archives its rows name. The rows arrive
// first, so a version may be without tiles for a while.
type Sync struct {
	d       SyncDeps
	window  time.Duration
	wake    chan struct{}
	missing atomic.Int64
}

// NewSync creates a Sync.
func NewSync(d SyncDeps) *Sync {
	return &Sync{d: d, window: rateWindow, wake: make(chan struct{}, 1)}
}

// Wake has Run look for changes of the versions now.
func (s *Sync) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Missing returns how many versions had no tiles after the last pass, for
// GET /api/status.
func (s *Sync) Missing(context.Context) any { return s.missing.Load() }

// Run keeps the versions complete until ctx is done.
func (s *Sync) Run(ctx context.Context) {
	for ctx.Err() == nil {
		wait := syncRecheck

		missing, err := s.Pass(ctx)
		if ctx.Err() != nil {
			return
		}

		if err != nil {
			slog.WarnContext(ctx, "getting map versions failed", "error", err)
		}

		if missing > 0 {
			slog.InfoContext(ctx, "map versions without tiles", "count", missing)
		}

		switch {
		case errors.Is(err, errSlow):
			wait = syncSlowRetry
		case err != nil || missing > 0:
			wait = syncRetry
		}

		s.wait(ctx, wait)
	}
}

func (s *Sync) wait(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-timer.C:
	case <-s.wake:
	}
}

// Pass gets the missing versions once, deletes those the cloud deleted, and
// returns how many are still missing.
func (s *Sync) Pass(ctx context.Context) (missing int, err error) {
	if !s.d.HasData(ctx) {
		return 0, nil
	}

	archives, err := s.d.Index.ListMapVersionArchives(ctx)
	if err != nil {
		return 0, err
	}

	defer func() { s.missing.Store(int64(missing)) }()

	pruneErr := s.prune(archives)

	todo := slices.DeleteFunc(slices.Clone(archives), s.complete)
	if len(todo) == 0 {
		return 0, pruneErr
	}

	remotes, err := s.d.Remotes(ctx)
	if err != nil {
		return len(todo), errors.Join(pruneErr, err)
	}

	errs := []error{pruneErr}

	for _, a := range todo {
		if ctx.Err() != nil {
			return missing, ctx.Err()
		}

		// Not hashed at the cloud yet.
		if a.SHA256 == "" {
			missing++
			continue
		}

		var err error
		if remotes, err = s.get(ctx, a, archives, remotes); err != nil {
			missing++

			errs = append(errs, fmt.Errorf("map %s version %s: %w", a.MapUUID, a.Version, err))
		}
	}

	return missing, errors.Join(errs...)
}

// get downloads and stores one version. It returns the remotes without those
// that failed, so an unreachable one costs a pass one timeout rather than one
// per version.
func (s *Sync) get(ctx context.Context, a domain.MapVersionArchive, all []domain.MapVersionArchive, remotes []Remote) ([]Remote, error) {
	part := filepath.Join(tilearchive.UploadsDir(s.d.DataRoot), a.SHA256+partSuffix)

	if err := os.MkdirAll(filepath.Dir(part), 0o750); err != nil {
		return remotes, fmt.Errorf("prepare downloads: %w", err)
	}

	if err := s.copyLocal(a, all, part); err != nil {
		return remotes, err
	}

	// Copied, or downloaded before a crash: no instance needs to be reachable.
	if digest, err := hashFile(part); err != nil || digest != a.SHA256 {
		if remotes, err = s.download(ctx, a.SHA256, part, remotes); err != nil {
			return remotes, err
		}
	}

	if err := s.store(a, part); err != nil {
		return remotes, err
	}

	slog.InfoContext(ctx, "got a map version", "map_id", a.MapUUID, "version", a.Version, "size", a.Size)

	return remotes, nil
}

// copyLocal makes part from another version with the same archive, if there
// is one, as after copying a map.
func (s *Sync) copyLocal(a domain.MapVersionArchive, all []domain.MapVersionArchive, part string) error {
	i := slices.IndexFunc(all, func(o domain.MapVersionArchive) bool { return o.SHA256 == a.SHA256 && s.complete(o) })
	if i < 0 {
		return nil
	}

	if err := os.Remove(part); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("copy archive: %w", err)
	}

	if err := tilearchive.CopyFile(tilearchive.MapVersionArchivePath(s.d.DataRoot, all[i].MapUUID, all[i].Version), part); err != nil {
		return fmt.Errorf("copy archive: %w", err)
	}

	return nil
}

// download completes part from the first of remotes that can.
func (s *Sync) download(ctx context.Context, digest, part string, remotes []Remote) (working []Remote, err error) {
	f, err := os.OpenFile(part, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G304: named by a digest under the server data root
	if err != nil {
		return remotes, fmt.Errorf("open download: %w", err)
	}
	defer func() { _ = f.Close() }()

	errs := []error{errors.New("no instance has the archive")}

	for i, r := range remotes {
		if ctx.Err() != nil {
			return remotes, ctx.Err()
		}

		err := s.downloadFrom(ctx, r, digest, f)

		switch {
		case err == nil:
			return append(working, remotes[i:]...), nil
		case errors.Is(err, replica.ErrGone):
			working = append(working, r)
		default:
			errs = append(errs, fmt.Errorf("%s: %w", r.Name, err))
		}
	}

	return working, errors.Join(errs...)
}

// downloadFrom gives up on a link slower than MinRate. What arrived stays in
// f, so also a slow link gets there in the end.
func (s *Sync) downloadFrom(ctx context.Context, r Remote, digest string, f *os.File) error {
	if s.d.MinRate <= 0 {
		return r.Download(ctx, digest, f)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	done := make(chan struct{})
	watched := make(chan struct{})

	go func() {
		defer close(watched)

		s.watchRate(done, f, func() { cancel(errSlow) })
	}()

	err := r.Download(ctx, digest, f)

	close(done)
	<-watched

	if err != nil && errors.Is(context.Cause(ctx), errSlow) {
		return errSlow
	}

	return err
}

func (s *Sync) watchRate(done <-chan struct{}, f *os.File, tooSlow func()) {
	ticker := time.NewTicker(s.window)
	defer ticker.Stop()

	want := int64(float64(s.d.MinRate) * s.window.Seconds())
	last := fileSize(f)

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			size := fileSize(f)
			if size-last < want {
				tooSlow()
				return
			}

			last = size
		}
	}
}

func fileSize(f *os.File) int64 {
	info, err := f.Stat()
	if err != nil {
		return 0
	}

	return info.Size()
}

// store extracts the verified archive part and puts it and the tiles into
// place. The digest file comes last: without it the version counts as missing,
// so a crash only repeats the work.
func (s *Sync) store(a domain.MapVersionArchive, part string) error {
	// The version becomes part of paths.
	if !tilearchive.NumericSegmentRE.MatchString(a.Version) {
		return fmt.Errorf("invalid version %q", a.Version)
	}

	staging, err := tilearchive.ExtractArchive(part, tilearchive.MapDir(s.d.DataRoot, a.MapUUID))
	if err != nil {
		return fmt.Errorf("extract archive: %w", err)
	}
	defer func() { _ = os.RemoveAll(staging) }()

	if err := tilearchive.WriteTileIndex(staging); err != nil {
		return err
	}

	if err := s.remove(a.MapUUID, a.Version); err != nil {
		return err
	}

	if err := os.Rename(staging, tilearchive.MapVersionDir(s.d.DataRoot, a.MapUUID, a.Version)); err != nil {
		return fmt.Errorf("store version: %w", err)
	}

	if err := tilearchive.EnsureArchivesDir(s.d.DataRoot, s.d.Perms.Dir); err != nil {
		return err
	}

	// Kept byte for byte, for the other caches.
	if err := os.Chmod(part, s.d.Perms.File); err != nil {
		return fmt.Errorf("store archive: %w", err)
	}

	if err := os.Rename(part, tilearchive.MapVersionArchivePath(s.d.DataRoot, a.MapUUID, a.Version)); err != nil {
		return fmt.Errorf("store archive: %w", err)
	}

	if err := os.WriteFile(s.digestPath(a.MapUUID, a.Version), []byte(a.SHA256), 0o600); err != nil {
		return fmt.Errorf("store digest: %w", err)
	}

	return nil
}

// remove deletes a version's files, the digest first.
func (s *Sync) remove(mapID uuid.UUID, version string) error {
	if err := os.Remove(s.digestPath(mapID, version)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove digest: %w", err)
	}

	if err := tilearchive.DataRoot(s.d.DataRoot).RemoveVersionFiles(mapID, version); err != nil {
		return fmt.Errorf("remove version: %w", err)
	}

	return nil
}

func (s *Sync) digestPath(mapID uuid.UUID, version string) string {
	return strings.TrimSuffix(tilearchive.MapVersionArchivePath(s.d.DataRoot, mapID, version), ".zip") + digestSuffix
}

func (s *Sync) complete(a domain.MapVersionArchive) bool {
	digest, err := os.ReadFile(s.digestPath(a.MapUUID, a.Version))
	return err == nil && a.SHA256 != "" && string(digest) == a.SHA256
}

// Open is Recorder.Open for a cache, which has some of the archives only.
func (s *Sync) Open(ctx context.Context, digest string) (io.ReadSeekCloser, error) {
	return openArchive(ctx, s.d.Index, s.d.DataRoot, digest, s.complete)
}

// prune deletes the versions Sync stored that are not in archives, and the
// downloads nobody waits for.
func (s *Sync) prune(archives []domain.MapVersionArchive) error {
	versions, parts := map[string]bool{}, map[string]bool{}
	for _, a := range archives {
		versions[filepath.Base(s.digestPath(a.MapUUID, a.Version))] = true
		parts[a.SHA256+partSuffix] = true
	}

	var errs []error

	stored, err := readNames(tilearchive.ArchivesDir(s.d.DataRoot), digestSuffix)
	errs = append(errs, err)

	for _, name := range stored {
		if versions[name] {
			continue
		}

		mapName, version, _ := strings.Cut(strings.TrimSuffix(name, digestSuffix), "_")

		mapID, err := uuid.Parse(mapName)
		if err != nil || !tilearchive.NumericSegmentRE.MatchString(version) {
			continue
		}

		errs = append(errs, s.remove(mapID, version))
		// Fails while the map has other versions.
		_ = os.Remove(tilearchive.MapDir(s.d.DataRoot, mapID))
	}

	downloads, err := readNames(tilearchive.UploadsDir(s.d.DataRoot), partSuffix)
	errs = append(errs, err)

	for _, name := range downloads {
		// Only a digest's: another name is an upload's of before.
		if !parts[name] && len(name) == 64+len(partSuffix) {
			errs = append(errs, os.Remove(filepath.Join(tilearchive.UploadsDir(s.d.DataRoot), name)))
		}
	}

	return errors.Join(errs...)
}

func readNames(dir, suffix string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}

	var names []string

	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), suffix) {
			names = append(names, e.Name())
		}
	}

	return names, nil
}
