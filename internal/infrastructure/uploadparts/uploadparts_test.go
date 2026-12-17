package uploadparts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

// recorded is what an earlier chunk stored.
const recorded = "abc"

var errBrokenReader = errors.New("connection reset")

// brokenReader yields data and then fails, like a client that hangs up
// mid-chunk.
type brokenReader struct{ data io.Reader }

func (b *brokenReader) Read(p []byte) (int, error) {
	n, err := b.data.Read(p)
	if errors.Is(err, io.EOF) {
		return n, errBrokenReader
	}

	return n, err
}

func TestWriteChunk(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		existing string
		offset   int64
		chunk    io.Reader
		wantEnd  int64
		wantData string
		wantErr  error
	}{
		{name: "first chunk", offset: 0, chunk: strings.NewReader(recorded), wantEnd: 3, wantData: recorded},
		{name: "appends at offset", existing: recorded, offset: 3, chunk: strings.NewReader("def"), wantEnd: 6, wantData: recorded + "def"},
		{name: "drops an unrecorded tail", existing: recorded + "XYZ", offset: 3, chunk: strings.NewReader("def"), wantEnd: 6, wantData: recorded + "def"},
		{name: "file shorter than offset", existing: "ab", offset: 3, chunk: strings.NewReader("def"), wantErr: ErrDataLost, wantData: "ab"},
		{name: "broken chunk keeps nothing", existing: recorded, offset: 3, chunk: &brokenReader{strings.NewReader("de")}, wantErr: errBrokenReader, wantData: recorded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			id := uuid.New()

			if err := Create(root, id); err != nil {
				t.Fatalf("Create: %v", err)
			}

			if err := os.WriteFile(Path(root, id), []byte(tt.existing), 0o600); err != nil {
				t.Fatalf("write existing data: %v", err)
			}

			end, err := WriteChunk(root, id, tt.offset, tt.chunk)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("WriteChunk error = %v, want %v", err, tt.wantErr)
			}

			if err == nil && end != tt.wantEnd {
				t.Errorf("end = %d, want %d", end, tt.wantEnd)
			}

			got, err := os.ReadFile(Path(root, id))
			if err != nil {
				t.Fatalf("read part file: %v", err)
			}

			if string(got) != tt.wantData {
				t.Errorf("part file = %q, want %q", got, tt.wantData)
			}
		})
	}
}

func TestWriteChunkMissingFile(t *testing.T) {
	t.Parallel()

	_, err := WriteChunk(t.TempDir(), uuid.New(), 0, strings.NewReader("abc"))
	if !errors.Is(err, ErrDataLost) {
		t.Fatalf("WriteChunk error = %v, want ErrDataLost", err)
	}
}

func TestCreateRefusesExisting(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	id := uuid.New()

	if err := Create(root, id); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := Create(root, id); err == nil {
		t.Fatal("second Create succeeded, want an error")
	}
}

func TestSHA256(t *testing.T) {
	t.Parallel()

	const data = "tile archive"

	sum := sha256.Sum256([]byte(data))
	want := hex.EncodeToString(sum[:])

	tests := []struct {
		name    string
		create  bool
		size    int64
		want    string
		wantErr error
	}{
		{name: "matching size", create: true, size: int64(len(data)), want: want},
		{name: "size differs", create: true, size: int64(len(data)) + 1, wantErr: ErrDataLost},
		{name: "missing file", size: int64(len(data)), wantErr: ErrDataLost},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			id := uuid.New()

			if tt.create {
				if err := Create(root, id); err != nil {
					t.Fatalf("Create: %v", err)
				}

				if _, err := WriteChunk(root, id, 0, strings.NewReader(data)); err != nil {
					t.Fatalf("WriteChunk: %v", err)
				}
			}

			got, err := SHA256(root, id, tt.size)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SHA256 error = %v, want %v", err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("SHA256 = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRemove(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	id := uuid.New()

	if err := Create(root, id); err != nil {
		t.Fatalf("Create: %v", err)
	}

	for range 2 {
		if err := Remove(root, id); err != nil {
			t.Fatalf("Remove: %v", err)
		}
	}

	if _, err := os.Stat(Path(root, id)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("part file still there: %v", err)
	}
}

func TestRemoveOrphans(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	known, orphan := uuid.New(), uuid.New()

	for _, id := range []uuid.UUID{known, orphan} {
		if err := Create(root, id); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	stray := filepath.Join(tilearchive.UploadsDir(root), "stray.tmp")
	if err := os.WriteFile(stray, nil, 0o600); err != nil {
		t.Fatalf("write stray file: %v", err)
	}

	removed, err := RemoveOrphans(root, func() (map[uuid.UUID]bool, error) {
		return map[uuid.UUID]bool{known: true}, nil
	})
	if err != nil {
		t.Fatalf("RemoveOrphans: %v", err)
	}

	if removed != 2 {
		t.Errorf("removed = %d, want 2", removed)
	}

	for path, wantExists := range map[string]bool{Path(root, known): true, Path(root, orphan): false, stray: false} {
		_, err := os.Stat(path)
		if exists := err == nil; exists != wantExists {
			t.Errorf("%s exists = %v, want %v", filepath.Base(path), exists, wantExists)
		}
	}
}

func TestRemoveOrphansSkipsLookupWhenEmpty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, root string)
	}{
		{name: "no uploads dir", setup: func(*testing.T, string) {}},
		{name: "empty uploads dir", setup: func(t *testing.T, root string) {
			t.Helper()

			if err := os.MkdirAll(tilearchive.UploadsDir(root), 0o750); err != nil {
				t.Fatalf("create uploads dir: %v", err)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			tt.setup(t, root)

			removed, err := RemoveOrphans(root, func() (map[uuid.UUID]bool, error) {
				t.Error("known called, want no database lookup")
				return nil, nil
			})
			if err != nil || removed != 0 {
				t.Errorf("RemoveOrphans = %d, %v; want 0, nil", removed, err)
			}
		})
	}
}
