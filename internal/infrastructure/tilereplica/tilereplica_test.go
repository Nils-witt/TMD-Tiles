package tilereplica

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-kit/replica"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

const tile = "0/0/0.png"

// fakeIndex is the table of archives, the same at the cloud and its caches.
type fakeIndex struct{ rows []domain.MapVersionArchive }

func (f *fakeIndex) ListMapVersionArchives(context.Context) ([]domain.MapVersionArchive, error) {
	return slices.Clone(f.rows), nil
}

func (f *fakeIndex) FindMapVersionArchives(_ context.Context, sha256 string) ([]domain.MapVersionArchive, error) {
	return slices.DeleteFunc(slices.Clone(f.rows), func(a domain.MapVersionArchive) bool { return a.SHA256 != sha256 }), nil
}

func (f *fakeIndex) SetMapVersionArchive(_ context.Context, a domain.MapVersionArchive) error {
	for i, row := range f.rows {
		if row.MapUUID == a.MapUUID && row.Version == a.Version {
			f.rows[i] = a
		}
	}

	return nil
}

func write(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// addVersion stores a version at the cloud.
func (f *fakeIndex) addVersion(t *testing.T, root string, mapID uuid.UUID, version, content string) {
	t.Helper()

	dir := tilearchive.MapVersionDir(root, mapID, version)
	write(t, filepath.Join(dir, tile), content)

	if err := tilearchive.WriteVersionArchive(dir, tilearchive.MapVersionArchivePath(root, mapID, version), 0o600); err != nil {
		t.Fatal(err)
	}

	f.rows = append(f.rows, domain.MapVersionArchive{MapUUID: mapID, Version: version})
}

type opener func(ctx context.Context, digest string) (io.ReadSeekCloser, error)

// remote serves what open does, as replica.Client gets it.
func remote(open opener, downloads *int) Remote {
	return Remote{Name: "cloud", Download: func(ctx context.Context, digest string, dst *os.File) error {
		src, err := open(ctx, digest)
		if errors.Is(err, fs.ErrNotExist) {
			return replica.ErrGone
		}

		if err != nil {
			return err
		}

		defer func() { _ = src.Close() }()

		*downloads++

		_, err = io.Copy(dst, src)

		return err
	}}
}

func newTestSync(index Index, root string, remotes ...Remote) *Sync {
	return NewSync(SyncDeps{
		Index: index, DataRoot: root, Perms: tilearchive.DefaultArchivePerms,
		Remotes: func(context.Context) ([]Remote, error) { return remotes, nil },
		HasData: func(context.Context) bool { return true },
	})
}

func pass(t *testing.T, s *Sync, wantMissing int) {
	t.Helper()

	if missing, err := s.Pass(t.Context()); missing != wantMissing || err != nil && wantMissing == 0 {
		t.Fatalf("Pass() = %d, %v, want %d missing", missing, err, wantMissing)
	}
}

func hasTile(t *testing.T, root string, mapID uuid.UUID, version, want string) {
	t.Helper()

	got, err := os.ReadFile(filepath.Join(tilearchive.MapVersionDir(root, mapID, version), tile))
	if want == "" && errors.Is(err, fs.ErrNotExist) {
		return
	}

	if string(got) != want {
		t.Errorf("version %s has the tile %q, %v, want %q", version, got, err, want)
	}
}

func TestSync_GetsKeepsAndDeletesVersions(t *testing.T) {
	t.Parallel()

	cloudRoot, aRoot, bRoot := t.TempDir(), t.TempDir(), t.TempDir()
	mapID, copyID := uuid.New(), uuid.New()
	index := &fakeIndex{}
	cloud := Recorder{Index: index, DataRoot: cloudRoot}

	index.addVersion(t, cloudRoot, mapID, "1", "one")
	index.addVersion(t, cloudRoot, copyID, "1", "one")

	var downloads int

	a := newTestSync(index, aRoot, remote(cloud.Open, &downloads))

	// Not hashed yet.
	pass(t, a, 2)

	if err := cloud.Record(t.Context()); err != nil {
		t.Fatal(err)
	}

	pass(t, a, 0)
	hasTile(t, aRoot, mapID, "1", "one")
	hasTile(t, aRoot, copyID, "1", "one")

	if downloads != 1 {
		t.Errorf("downloaded %d times what both maps share", downloads)
	}

	// Another cache gets it from the first one.
	b := newTestSync(index, bRoot, remote(a.Open, &downloads))

	pass(t, b, 0)
	hasTile(t, bRoot, mapID, "1", "one")

	// A second pass has nothing to do.
	before := downloads

	pass(t, a, 0)

	if downloads != before {
		t.Error("downloaded a complete version again")
	}

	// The cloud deletes a version; a directory the cache did not get stays.
	foreign := uuid.New()
	write(t, filepath.Join(tilearchive.MapVersionDir(aRoot, foreign, "3"), tile), "foreign")
	write(t, tilearchive.MapVersionArchivePath(aRoot, foreign, "3"), "foreign")

	index.rows = slices.DeleteFunc(index.rows, func(r domain.MapVersionArchive) bool { return r.MapUUID == copyID })

	pass(t, a, 0)
	hasTile(t, aRoot, copyID, "1", "")
	hasTile(t, aRoot, mapID, "1", "one")
	hasTile(t, aRoot, foreign, "3", "foreign")
}

func TestSync_KeepsVersionsWithoutTheCloudsRows(t *testing.T) {
	t.Parallel()

	cloudRoot, root, mapID := t.TempDir(), t.TempDir(), uuid.New()
	index := &fakeIndex{}
	cloud := Recorder{Index: index, DataRoot: cloudRoot}
	index.addVersion(t, cloudRoot, mapID, "1", "one")

	if err := cloud.Record(t.Context()); err != nil {
		t.Fatal(err)
	}

	var downloads int

	s := newTestSync(index, root, remote(cloud.Open, &downloads))
	pass(t, s, 0)

	// The database was lost, the tiles were not.
	index.rows = nil
	s.d.HasData = func(context.Context) bool { return false }

	pass(t, s, 0)
	hasTile(t, root, mapID, "1", "one")
}

func TestRecorder_HashesARebuiltArchiveAgain(t *testing.T) {
	t.Parallel()

	root, mapID := t.TempDir(), uuid.New()
	index := &fakeIndex{}
	index.addVersion(t, root, mapID, "1", "one")

	r := Recorder{Index: index, DataRoot: root}
	if err := r.Record(t.Context()); err != nil {
		t.Fatal(err)
	}

	first := index.rows[0].SHA256

	write(t, tilearchive.MapVersionArchivePath(root, mapID, "1"), "rebuilt")

	if err := r.Record(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(first) != 64 || index.rows[0].SHA256 == first {
		t.Errorf("digest %q, was %q", index.rows[0].SHA256, first)
	}
}

func TestSync_GivesWayOnASlowLinkAndGoesOnLater(t *testing.T) {
	t.Parallel()

	cloudRoot, root, mapID := t.TempDir(), t.TempDir(), uuid.New()
	index := &fakeIndex{}
	cloud := Recorder{Index: index, DataRoot: cloudRoot}
	index.addVersion(t, cloudRoot, mapID, "1", "one")

	if err := cloud.Record(t.Context()); err != nil {
		t.Fatal(err)
	}

	slow := Remote{Name: "slow", Download: func(ctx context.Context, _ string, dst *os.File) error {
		if _, err := dst.WriteString("start"); err != nil {
			return err
		}

		<-ctx.Done()

		return ctx.Err()
	}}

	s := newTestSync(index, root, slow)
	s.d.MinRate, s.window = 1<<20, 20*time.Millisecond

	missing, err := s.Pass(t.Context())
	if missing != 1 || !errors.Is(err, errSlow) {
		t.Errorf("Pass() = %d, %v", missing, err)
	}

	part, err := os.ReadFile(filepath.Join(tilearchive.UploadsDir(root), index.rows[0].SHA256+partSuffix))
	if string(part) != "start" {
		t.Errorf("kept %q, %v of the download", part, err)
	}
}
