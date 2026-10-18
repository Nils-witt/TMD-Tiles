package tilearchive

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

// readZip returns archivePath's entries as name -> content.
func readZip(t *testing.T, archivePath string) map[string]string {
	t.Helper()

	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer func() { _ = zr.Close() }()

	got := make(map[string]string)

	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}

		data, err := io.ReadAll(rc)
		_ = rc.Close()

		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}

		got[f.Name] = string(data)
	}

	return got
}

func TestWriteVersionArchive(t *testing.T) {
	t.Parallel()

	mapDir := t.TempDir()
	versionDir := filepath.Join(mapDir, "1")
	writeFile(t, filepath.Join(versionDir, "0", "0", "0.png"), "zip-tile-a")
	writeFile(t, filepath.Join(versionDir, "2", "1", "1.png"), "zip-tile-b")
	writeFile(t, filepath.Join(versionDir, "index.json"), `{"tiles":[]}`)

	archivePath := filepath.Join(mapDir, "1.zip")

	if err := WriteVersionArchive(versionDir, archivePath, 0o600); err != nil {
		t.Fatalf("WriteVersionArchive: %v", err)
	}

	got := readZip(t, archivePath)
	want := map[string]string{
		"0/0/0.png":  "zip-tile-a",
		"2/1/1.png":  "zip-tile-b",
		"index.json": `{"tiles":[]}`,
	}

	if len(got) != len(want) {
		t.Errorf("entries = %v; want %v", got, want)
	}

	for name, content := range want {
		if got[name] != content {
			t.Errorf("%s = %q; want %q", name, got[name], content)
		}
	}

	// No temporary file is left behind next to the archive.
	entries, err := os.ReadDir(mapDir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 2 {
		t.Errorf("map dir has %d entries; want the version dir and its archive", len(entries))
	}
}

// assertMode fails t unless path's permission bits are want.
func assertMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}

	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %#o; want %#o", path, got, want)
	}
}

func TestWriteVersionArchiveMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode fs.FileMode
	}{
		{name: "private", mode: 0o600},
		{name: "readable by others", mode: 0o644},
		{name: "group readable", mode: 0o640},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mapDir := t.TempDir()
			versionDir := filepath.Join(mapDir, "1")
			writeFile(t, filepath.Join(versionDir, "0", "0", "0.png"), "tile")

			archivePath := filepath.Join(mapDir, "1.zip")

			if err := WriteVersionArchive(versionDir, archivePath, tt.mode); err != nil {
				t.Fatalf("WriteVersionArchive: %v", err)
			}

			assertMode(t, archivePath, tt.mode)
		})
	}
}

func TestCopyArchive(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := filepath.Join(dir, "src.zip")
	dst := filepath.Join(dir, "dst.zip")

	writeFile(t, src, "zip")

	if err := CopyArchive(src, dst, 0o644); err != nil {
		t.Fatalf("CopyArchive: %v", err)
	}

	if data, _ := os.ReadFile(dst); string(data) != "zip" {
		t.Errorf("copy = %q; want %q", data, "zip")
	}

	assertMode(t, dst, 0o644)

	if err := CopyArchive(filepath.Join(dir, "missing.zip"), filepath.Join(dir, "other.zip"), 0o644); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("CopyArchive of a missing archive = %v; want os.ErrNotExist", err)
	}
}

func TestWriteVersionArchiveMissingDir(t *testing.T) {
	t.Parallel()

	mapDir := t.TempDir()
	archivePath := filepath.Join(mapDir, "1.zip")

	if err := WriteVersionArchive(filepath.Join(mapDir, "1"), archivePath, 0o600); err == nil {
		t.Fatal("WriteVersionArchive succeeded for a missing version dir")
	}

	entries, err := os.ReadDir(mapDir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Errorf("failed write left %d entries behind", len(entries))
	}
}

func TestEnsureTileIndexesBackfillsArchive(t *testing.T) {
	t.Parallel()

	dataRoot := t.TempDir()
	overlayDir := filepath.Join(dataRoot, "overlay")
	writeFile(t, filepath.Join(overlayDir, "1", "0", "0", "0.png"), "backfill-tile")
	writeFile(t, filepath.Join(overlayDir, "2", "0", "0", "0.png"), "other-tile")

	// Version 2 already has an archive, which must be left alone.
	writeFile(t, filepath.Join(ArchivesDir(dataRoot), "overlay_2.zip"), "existing")

	if err := EnsureTileIndexes(dataRoot, DefaultArchivePerms); err != nil {
		t.Fatalf("EnsureTileIndexes: %v", err)
	}

	got := readZip(t, filepath.Join(ArchivesDir(dataRoot), "overlay_1.zip"))
	if got["0/0/0.png"] != "backfill-tile" || got["index.json"] == "" {
		t.Errorf("backfilled archive = %v; want the tile and index.json", got)
	}

	if data, _ := os.ReadFile(filepath.Join(ArchivesDir(dataRoot), "overlay_2.zip")); string(data) != "existing" {
		t.Errorf("existing archive was rewritten: %q", data)
	}
}

func TestEnsureTileIndexesAppliesArchivePerms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		perms ArchivePerms
	}{
		{name: "loosened", perms: ArchivePerms{File: 0o644, Dir: 0o755}},
		{name: "default", perms: DefaultArchivePerms},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dataRoot := t.TempDir()
			writeFile(t, filepath.Join(dataRoot, "overlay", "1", "0", "0", "0.png"), "tile")
			writeFile(t, filepath.Join(dataRoot, "overlay", "2", "0", "0", "0.png"), "tile")

			// Version 2's archive predates the setting: it keeps its
			// content but gets the configured mode.
			existing := filepath.Join(ArchivesDir(dataRoot), "overlay_2.zip")
			writeFile(t, existing, "existing")

			if err := os.Chmod(existing, 0o400); err != nil {
				t.Fatal(err)
			}

			if err := EnsureTileIndexes(dataRoot, tt.perms); err != nil {
				t.Fatalf("EnsureTileIndexes: %v", err)
			}

			assertMode(t, ArchivesDir(dataRoot), tt.perms.Dir)
			assertMode(t, filepath.Join(ArchivesDir(dataRoot), "overlay_1.zip"), tt.perms.File)
			assertMode(t, existing, tt.perms.File)

			if data, _ := os.ReadFile(existing); string(data) != "existing" {
				t.Errorf("existing archive was rewritten: %q", data)
			}
		})
	}
}

func TestRemoveMapFiles(t *testing.T) {
	t.Parallel()

	dataRoot := t.TempDir()
	id := uuid.New()
	other := uuid.New()

	writeFile(t, filepath.Join(MapDir(dataRoot, id), "1", "0", "0", "0.png"), "tile")
	writeFile(t, MapVersionArchivePath(dataRoot, id, "1"), "zip-1")
	writeFile(t, MapVersionArchivePath(dataRoot, id, "12"), "zip-12")
	writeFile(t, MapVersionArchivePath(dataRoot, other, "1"), "other-zip")

	if err := RemoveMapFiles(dataRoot, id); err != nil {
		t.Fatalf("RemoveMapFiles: %v", err)
	}

	if _, err := os.Stat(MapDir(dataRoot, id)); !os.IsNotExist(err) {
		t.Errorf("map directory still exists (err=%v)", err)
	}

	entries, err := os.ReadDir(ArchivesDir(dataRoot))
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 || entries[0].Name() != other.String()+"_1.zip" {
		t.Errorf("archives dir after removal = %v; want only the other map's archive", entries)
	}
}
