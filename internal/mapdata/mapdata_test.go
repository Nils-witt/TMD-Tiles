package mapdata_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/mapdata"
	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
)

// fakeStore answers every deletion with err.
type fakeStore struct{ err error }

func (f fakeStore) DeleteMap(context.Context, uuid.UUID) error { return f.err }

func (f fakeStore) DeleteMapVersion(context.Context, uuid.UUID, string) error { return f.err }

// writeFile creates path, and its parent directories, with some content.
func writeFile(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// seedVersions writes versions 1 and 2 of map id, each with a tile and an
// archive.
func seedVersions(t *testing.T, dataRoot string, id uuid.UUID) {
	t.Helper()

	for _, v := range []string{"1", "2"} {
		writeFile(t, filepath.Join(tilearchive.MapVersionDir(dataRoot, id, v), "0", "0", "0.png"))
		writeFile(t, tilearchive.MapVersionArchivePath(dataRoot, id, v))
	}
}

// checkErr checks err, returned by fn, against the wanted outcome: matching
// wantErr (if set) and ErrFilesLeft (if wantFilesErr), and nil otherwise.
func checkErr(t *testing.T, fn string, err, wantErr error, wantFilesErr bool) {
	t.Helper()

	if wantErr != nil && !errors.Is(err, wantErr) {
		t.Errorf("%s() = %v, want %v", fn, err, wantErr)
	}

	if errors.Is(err, mapdata.ErrFilesLeft) != wantFilesErr {
		t.Errorf("%s() = %v, want ErrFilesLeft: %v", fn, err, wantFilesErr)
	}

	if wantErr == nil && !wantFilesErr && err != nil {
		t.Errorf("%s() = %v, want nil", fn, err)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()

	errDown := errors.New("database down")

	tests := []struct {
		name         string
		rowsErr      error
		breakFiles   bool // a file where the archives directory should be
		wantErr      error
		wantFilesErr bool
		wantGone     bool
	}{
		{"rows and files go", nil, false, nil, false, true},
		{"files of a map whose rows are already gone go too", store.ErrMapNotFound, false, store.ErrMapNotFound, false, true},
		{"files stay when the rows can't be deleted", errDown, false, errDown, false, false},
		{"leftover files are reported", nil, true, nil, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dataRoot := t.TempDir()
			id, other := uuid.New(), uuid.New()

			if tt.breakFiles {
				writeFile(t, tilearchive.ArchivesDir(dataRoot))
				writeFile(t, filepath.Join(tilearchive.MapDir(dataRoot, id), "1", "0.png"))
			} else {
				seedVersions(t, dataRoot, id)
				seedVersions(t, dataRoot, other)
			}

			err := mapdata.Delete(t.Context(), fakeStore{err: tt.rowsErr}, dataRoot, id)

			checkErr(t, "Delete", err, tt.wantErr, tt.wantFilesErr)

			if gone := !exists(tilearchive.MapDir(dataRoot, id)); gone != tt.wantGone {
				t.Errorf("map directory gone = %v, want %v", gone, tt.wantGone)
			}

			if !tt.breakFiles && !exists(tilearchive.MapVersionArchivePath(dataRoot, other, "1")) {
				t.Error("another map's archive was removed")
			}
		})
	}
}

func TestDeleteVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		rowsErr      error
		noArchive    bool // the version was never archived
		breakArchive bool // a non-empty directory where the archive should be
		wantErr      error
		wantFilesErr bool
		wantGone     bool
	}{
		{"rows, tiles and archive go", nil, false, false, nil, false, true},
		{"a version without an archive", nil, true, false, nil, false, true},
		{"files stay when the rows can't be deleted", store.ErrMapVersionCurrent, false, false, store.ErrMapVersionCurrent, false, false},
		{"leftover files are reported", nil, false, true, nil, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dataRoot := t.TempDir()
			id := uuid.New()
			seedVersions(t, dataRoot, id)

			archive := tilearchive.MapVersionArchivePath(dataRoot, id, "1")

			switch {
			case tt.noArchive:
				if err := os.Remove(archive); err != nil {
					t.Fatal(err)
				}
			case tt.breakArchive:
				if err := os.Remove(archive); err != nil {
					t.Fatal(err)
				}

				writeFile(t, filepath.Join(archive, "blocker"))
			}

			err := mapdata.DeleteVersion(t.Context(), fakeStore{err: tt.rowsErr}, dataRoot, id, "1")

			checkErr(t, "DeleteVersion", err, tt.wantErr, tt.wantFilesErr)

			if gone := !exists(tilearchive.MapVersionDir(dataRoot, id, "1")); gone != tt.wantGone {
				t.Errorf("version directory gone = %v, want %v", gone, tt.wantGone)
			}

			if !exists(tilearchive.MapVersionDir(dataRoot, id, "2")) || !exists(tilearchive.MapVersionArchivePath(dataRoot, id, "2")) {
				t.Error("another version's files were removed")
			}
		})
	}
}
