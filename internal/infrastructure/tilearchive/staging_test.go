package tilearchive

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRemoveStaleStaging(t *testing.T) {
	t.Parallel()

	now := time.Now()
	old := now.Add(-48 * time.Hour)
	cutoff := now.Add(-24 * time.Hour)

	tests := []struct {
		name      string
		path      string
		dir       bool
		modTime   time.Time
		wantGone  bool
		wantCount int
	}{
		{name: "stale staging dir", path: "map/.upload-123", dir: true, modTime: old, wantGone: true, wantCount: 1},
		{name: "stale staged archive", path: "map/.upload-123.zip", modTime: old, wantGone: true, wantCount: 1},
		{name: "fresh staging dir", path: "map/.upload-456", dir: true, modTime: now},
		{name: "old version dir", path: "map/3", dir: true, modTime: old},
		{name: "staging-like name in uploads dir", path: uploadsDirName + "/.upload-1", modTime: old},
		{name: "staging-like name in archives dir", path: archivesDirName + "/.upload-1", modTime: old},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			path := filepath.Join(root, filepath.FromSlash(tt.path))

			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatalf("create parent: %v", err)
			}

			if tt.dir {
				if err := os.MkdirAll(filepath.Join(path, "1", "2"), 0o750); err != nil {
					t.Fatalf("create dir: %v", err)
				}
			} else if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatalf("create file: %v", err)
			}

			if err := os.Chtimes(path, tt.modTime, tt.modTime); err != nil {
				t.Fatalf("set mod time: %v", err)
			}

			removed, err := RemoveStaleStaging(root, cutoff)
			if err != nil {
				t.Fatalf("RemoveStaleStaging: %v", err)
			}

			if removed != tt.wantCount {
				t.Errorf("removed = %d, want %d", removed, tt.wantCount)
			}

			_, err = os.Stat(path)
			if gone := os.IsNotExist(err); gone != tt.wantGone {
				t.Errorf("gone = %v, want %v", gone, tt.wantGone)
			}
		})
	}
}

func TestRemoveStaleStagingMissingRoot(t *testing.T) {
	t.Parallel()

	removed, err := RemoveStaleStaging(filepath.Join(t.TempDir(), "missing"), time.Now())
	if err != nil || removed != 0 {
		t.Errorf("RemoveStaleStaging = %d, %v; want 0, nil", removed, err)
	}
}
