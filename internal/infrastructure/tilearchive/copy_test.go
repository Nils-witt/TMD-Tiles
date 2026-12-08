package tilearchive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCopyDir(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "1")
	writeFile(t, filepath.Join(src, "0", "0", "0.png"), "tile-a")
	writeFile(t, filepath.Join(src, "2", "1", "1.png"), "tile-b")
	writeFile(t, filepath.Join(src, "index.json"), `{"tiles":[]}`)

	if err := os.MkdirAll(filepath.Join(src, "empty"), 0o750); err != nil {
		t.Fatal(err)
	}

	// A symlink (even one pointing outside the tree) must not be followed or copied.
	outside := filepath.Join(t.TempDir(), "secret")
	writeFile(t, outside, "secret")

	if err := os.Symlink(outside, filepath.Join(src, "link.png")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	dst := filepath.Join(t.TempDir(), "copy")

	if err := CopyDir(context.Background(), src, dst); err != nil {
		t.Fatalf("CopyDir: %v", err)
	}

	for path, want := range map[string]string{
		"0/0/0.png":  "tile-a",
		"2/1/1.png":  "tile-b",
		"index.json": `{"tiles":[]}`,
	} {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(path)))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", path, got, err, want)
		}
	}

	if fi, err := os.Stat(filepath.Join(dst, "empty")); err != nil || !fi.IsDir() {
		t.Errorf("empty directory not copied: %v", err)
	}

	if _, err := os.Lstat(filepath.Join(dst, "link.png")); !os.IsNotExist(err) {
		t.Errorf("symlink was copied (err=%v)", err)
	}

	// The copy is independent of the original.
	writeFile(t, filepath.Join(dst, "0", "0", "0.png"), "changed")

	if got, _ := os.ReadFile(filepath.Join(src, "0", "0", "0.png")); string(got) != "tile-a" {
		t.Errorf("editing the copy changed the original: %q", got)
	}
}

func TestCopyDirRefusesExistingDestination(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	writeFile(t, filepath.Join(src, "a.png"), "x")

	if err := CopyDir(context.Background(), src, t.TempDir()); err == nil {
		t.Fatal("CopyDir into an existing directory succeeded, want an error")
	}
}

func TestCopyDirStopsWhenCancelled(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	writeFile(t, filepath.Join(src, "a.png"), "x")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := CopyDir(ctx, src, filepath.Join(t.TempDir(), "copy"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("CopyDir with a cancelled context = %v, want context.Canceled", err)
	}
}
