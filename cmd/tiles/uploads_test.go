package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/uploadparts"
)

var errStore = errors.New("database down")

// fakeUploadStore holds sessions by id, with whether each has expired.
type fakeUploadStore struct {
	sessions  map[uuid.UUID]bool
	deleteErr error
	idsErr    error
}

func (f *fakeUploadStore) DeleteExpiredUploadSessions(context.Context) ([]uuid.UUID, error) {
	if f.deleteErr != nil {
		return nil, f.deleteErr
	}

	var expired []uuid.UUID

	for id, isExpired := range f.sessions {
		if isExpired {
			expired = append(expired, id)
			delete(f.sessions, id)
		}
	}

	return expired, nil
}

func (f *fakeUploadStore) UploadSessionIDs(context.Context) (map[uuid.UUID]bool, error) {
	if f.idsErr != nil {
		return nil, f.idsErr
	}

	ids := make(map[uuid.UUID]bool, len(f.sessions))
	for id := range f.sessions {
		ids[id] = true
	}

	return ids, nil
}

func TestSweepUploadsOnce(t *testing.T) {
	t.Parallel()

	live, expired, orphan := uuid.New(), uuid.New(), uuid.New()

	tests := []struct {
		name      string
		deleteErr error
		idsErr    error
		wantParts map[uuid.UUID]bool
	}{
		{name: "removes expired and orphaned parts", wantParts: map[uuid.UUID]bool{live: true, expired: false, orphan: false}},
		// The expired session's row stays, so its part is not an orphan.
		{name: "expiry query fails", deleteErr: errStore, wantParts: map[uuid.UUID]bool{live: true, expired: true, orphan: false}},
		// Without the known ids nothing may be judged an orphan.
		{name: "id query fails", idsErr: errStore, wantParts: map[uuid.UUID]bool{live: true, expired: false, orphan: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			for _, id := range []uuid.UUID{live, expired, orphan} {
				if err := uploadparts.Create(root, id); err != nil {
					t.Fatalf("Create: %v", err)
				}
			}

			stale := filepath.Join(root, uuid.NewString(), ".upload-1")
			if err := os.MkdirAll(stale, 0o750); err != nil {
				t.Fatalf("create staging dir: %v", err)
			}

			st := &fakeUploadStore{
				sessions:  map[uuid.UUID]bool{live: false, expired: true},
				deleteErr: tt.deleteErr,
				idsErr:    tt.idsErr,
			}

			// Run two days ahead, so the fresh staging dir counts as stale.
			sweepUploadsOnce(t.Context(), st, root, time.Now().Add(48*time.Hour))

			for id, wantExists := range tt.wantParts {
				_, err := os.Stat(uploadparts.Path(root, id))
				if exists := err == nil; exists != wantExists {
					t.Errorf("part %s exists = %v, want %v", id, exists, wantExists)
				}
			}

			if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("stale staging dir still there: %v", err)
			}
		})
	}
}
