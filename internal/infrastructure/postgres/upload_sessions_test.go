package postgres

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

const testUploadSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func mustCreateUploadSession(t *testing.T, s *Store, mapID uuid.UUID, user string, ttl time.Duration) domain.UploadSession {
	t.Helper()

	session, err := s.CreateUploadSession(t.Context(), domain.NewUploadSession{
		MapID: mapID, CreatedBy: user, Size: 10, SHA256: testUploadSHA256, TTL: ttl, MaxOpen: 3,
	})
	if err != nil {
		t.Fatalf("CreateUploadSession: %v", err)
	}

	return session
}

func TestUploadSessionLifecycle(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := t.Context()
	user := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, user)
	session := mustCreateUploadSession(t, s, mapID, user, time.Hour)

	if session.Offset != 0 || session.Size != 10 || !session.ExpiresAt.After(time.Now()) {
		t.Fatalf("new session = %+v", session)
	}

	if _, err := s.ClaimUploadChunk(ctx, mapID, session.ID, user, 0, time.Minute); err != nil {
		t.Fatalf("ClaimUploadChunk: %v", err)
	}

	if _, err := s.ClaimUploadChunk(ctx, mapID, session.ID, user, 0, time.Minute); !errors.Is(err, domain.ErrUploadSessionBusy) {
		t.Fatalf("second claim error = %v, want ErrUploadSessionBusy", err)
	}

	if err := s.FinishUploadChunk(ctx, session.ID, 4); err != nil {
		t.Fatalf("FinishUploadChunk: %v", err)
	}

	got, err := s.ClaimUploadChunk(ctx, mapID, session.ID, user, 0, time.Minute)
	if !errors.Is(err, domain.ErrUploadOffsetMismatch) || got.Offset != 4 {
		t.Fatalf("stale offset claim = %d, %v; want 4, ErrUploadOffsetMismatch", got.Offset, err)
	}

	if _, err := s.ClaimUploadCompletion(ctx, mapID, session.ID, user, time.Minute); !errors.Is(err, domain.ErrUploadIncomplete) {
		t.Fatalf("early completion error = %v, want ErrUploadIncomplete", err)
	}

	if _, err := s.ClaimUploadChunk(ctx, mapID, session.ID, user, 4, time.Minute); err != nil {
		t.Fatalf("ClaimUploadChunk at 4: %v", err)
	}

	if err := s.FinishUploadChunk(ctx, session.ID, 10); err != nil {
		t.Fatalf("FinishUploadChunk: %v", err)
	}

	if _, err := s.ClaimUploadCompletion(ctx, mapID, session.ID, user, time.Minute); err != nil {
		t.Fatalf("ClaimUploadCompletion: %v", err)
	}

	if err := s.AbortUploadSession(ctx, mapID, session.ID, user); !errors.Is(err, domain.ErrUploadSessionBusy) {
		t.Fatalf("abort while finalizing error = %v, want ErrUploadSessionBusy", err)
	}

	if err := s.ReleaseUploadSession(ctx, session.ID); err != nil {
		t.Fatalf("ReleaseUploadSession: %v", err)
	}

	if err := s.AbortUploadSession(ctx, mapID, session.ID, user); err != nil {
		t.Fatalf("AbortUploadSession: %v", err)
	}

	if _, err := s.GetUploadSession(ctx, mapID, session.ID, user); !errors.Is(err, domain.ErrUploadSessionNotFound) {
		t.Fatalf("get after abort error = %v, want ErrUploadSessionNotFound", err)
	}
}

func TestUploadSessionScopedToCreatorAndMap(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, domain.Permissions{})
	other := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, owner)
	otherMap := mustCreateMap(t, s, owner)
	session := mustCreateUploadSession(t, s, mapID, owner, time.Hour)

	tests := []struct {
		name  string
		mapID uuid.UUID
		user  string
	}{
		{name: "another user", mapID: mapID, user: other},
		{name: "another map", mapID: otherMap, user: owner},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := s.GetUploadSession(t.Context(), tt.mapID, session.ID, tt.user); !errors.Is(err, domain.ErrUploadSessionNotFound) {
				t.Errorf("GetUploadSession error = %v, want ErrUploadSessionNotFound", err)
			}

			if _, err := s.ClaimUploadChunk(t.Context(), tt.mapID, session.ID, tt.user, 0, time.Minute); !errors.Is(err, domain.ErrUploadSessionNotFound) {
				t.Errorf("ClaimUploadChunk error = %v, want ErrUploadSessionNotFound", err)
			}

			if err := s.AbortUploadSession(t.Context(), tt.mapID, session.ID, tt.user); !errors.Is(err, domain.ErrUploadSessionNotFound) {
				t.Errorf("AbortUploadSession error = %v, want ErrUploadSessionNotFound", err)
			}
		})
	}
}

func TestUploadSessionLimit(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	user := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, user)

	// An expired session doesn't count against the limit.
	mustCreateUploadSession(t, s, mapID, user, -time.Second)

	for range 3 {
		mustCreateUploadSession(t, s, mapID, user, time.Hour)
	}

	_, err := s.CreateUploadSession(t.Context(), domain.NewUploadSession{
		MapID: mapID, CreatedBy: user, Size: 10, SHA256: testUploadSHA256, TTL: time.Hour, MaxOpen: 3,
	})
	if !errors.Is(err, domain.ErrUploadSessionLimit) {
		t.Fatalf("fourth session error = %v, want ErrUploadSessionLimit", err)
	}
}

func TestCreateUploadSessionUnknownMap(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	user := mustCreateUser(t, s, domain.Permissions{})

	_, err := s.CreateUploadSession(t.Context(), domain.NewUploadSession{
		MapID: uuid.New(), CreatedBy: user, Size: 10, SHA256: testUploadSHA256, TTL: time.Hour, MaxOpen: 3,
	})
	if !errors.Is(err, domain.ErrMapNotFound) {
		t.Fatalf("CreateUploadSession error = %v, want ErrMapNotFound", err)
	}
}

func TestExpiredUploadSessions(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := t.Context()
	user := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, user)
	live := mustCreateUploadSession(t, s, mapID, user, time.Hour)
	expired := mustCreateUploadSession(t, s, mapID, user, -time.Second)

	if _, err := s.GetUploadSession(ctx, mapID, expired.ID, user); !errors.Is(err, domain.ErrUploadSessionExpired) {
		t.Errorf("GetUploadSession error = %v, want ErrUploadSessionExpired", err)
	}

	if _, err := s.ClaimUploadChunk(ctx, mapID, expired.ID, user, 0, time.Minute); !errors.Is(err, domain.ErrUploadSessionExpired) {
		t.Errorf("ClaimUploadChunk error = %v, want ErrUploadSessionExpired", err)
	}

	deleted, err := s.DeleteExpiredUploadSessions(ctx)
	if err != nil {
		t.Fatalf("DeleteExpiredUploadSessions: %v", err)
	}

	// Other tests share the database, so only these two sessions are checked.
	if !slices.Contains(deleted, expired.ID) || slices.Contains(deleted, live.ID) {
		t.Errorf("deleted = %v, want %s and not %s", deleted, expired.ID, live.ID)
	}

	ids, err := s.UploadSessionIDs(ctx)
	if err != nil {
		t.Fatalf("UploadSessionIDs: %v", err)
	}

	if !ids[live.ID] || ids[expired.ID] {
		t.Errorf("UploadSessionIDs has live %v, expired %v; want true, false", ids[live.ID], ids[expired.ID])
	}
}
