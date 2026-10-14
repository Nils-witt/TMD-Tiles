package store

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

const testRefreshTTL = time.Hour

// mustCreateOIDCUser provisions an OIDC-linked account for a fresh subject
// and returns its username and that subject.
func mustCreateOIDCUser(t *testing.T, s *Store) (username, subject string) {
	t.Helper()

	subject = uniqueName("subject")

	u, err := s.CreateOIDCUser(t.Context(), uniqueName("oidc-user"), "https://idp.example.com", subject)
	if err != nil {
		t.Fatalf("CreateOIDCUser: %v", err)
	}

	return u.Username, subject
}

func mustCreateLoginSession(t *testing.T, s *Store, username, oidcSID string) NewLoginSession {
	t.Helper()

	session, err := s.CreateLoginSession(t.Context(), username, oidcSID, testRefreshTTL)
	if err != nil {
		t.Fatalf("CreateLoginSession: %v", err)
	}

	return session
}

// assertSessionActive checks LoginSessionActive(id) against want.
func assertSessionActive(t *testing.T, s *Store, id uuid.UUID, want bool) {
	t.Helper()

	active, err := s.LoginSessionActive(t.Context(), id)
	if err != nil {
		t.Fatalf("LoginSessionActive: %v", err)
	}

	if active != want {
		t.Fatalf("LoginSessionActive(%s) = %v, want %v", id, active, want)
	}
}

func TestCreateLoginSessionAndRotate(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username := mustCreateUser(t, s, Permissions{})
	session := mustCreateLoginSession(t, s, username, "")

	assertSessionActive(t, s, session.ID, true)

	rotated, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testRefreshTTL)
	if err != nil {
		t.Fatalf("RotateRefreshToken: %v", err)
	}

	if rotated.Username != username || rotated.SessionID != session.ID {
		t.Fatalf("rotated = (%q, %s), want (%q, %s)", rotated.Username, rotated.SessionID, username, session.ID)
	}

	if _, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testRefreshTTL); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("reusing a rotated refresh token: err = %v, want ErrInvalidRefreshToken", err)
	}
}

func TestLoginSessionActiveUnknown(t *testing.T) {
	t.Parallel()

	assertSessionActive(t, newTestStore(t), uuid.New(), false)
}

// TestRotateLegacyRefreshToken covers a refresh token issued before login
// sessions existed: redeeming it starts a session.
func TestRotateLegacyRefreshToken(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username := mustCreateUser(t, s, Permissions{})

	legacy, err := newRefreshTokenValue()
	if err != nil {
		t.Fatalf("newRefreshTokenValue: %v", err)
	}

	mustExec(t, s, `INSERT INTO refresh_tokens (token_hash, username, expires_at) VALUES (?, ?, ?)`,
		hashRefreshToken(legacy), username, time.Now().Add(time.Hour))

	rotated, err := s.RotateRefreshToken(t.Context(), legacy, testRefreshTTL)
	if err != nil {
		t.Fatalf("RotateRefreshToken: %v", err)
	}

	if rotated.SessionID == uuid.Nil {
		t.Fatal("rotating a legacy refresh token didn't start a login session")
	}

	assertSessionActive(t, s, rotated.SessionID, true)
}

func TestRevokeOIDCLoginSessionsBySID(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username, _ := mustCreateOIDCUser(t, s)
	sid := uniqueName("sid")

	target := mustCreateLoginSession(t, s, username, sid)
	sameSID := mustCreateLoginSession(t, s, username, sid)
	otherSID := mustCreateLoginSession(t, s, username, uniqueName("sid"))

	assertSessionActive(t, s, target.ID, true) // populate the cache, which revocation must drop

	revoked, err := s.RevokeOIDCLoginSessions(t.Context(), "", sid, time.Now())
	if err != nil {
		t.Fatalf("RevokeOIDCLoginSessions: %v", err)
	}

	if revoked != 2 {
		t.Fatalf("revoked = %d, want 2", revoked)
	}

	assertSessionActive(t, s, target.ID, false)
	assertSessionActive(t, s, sameSID.ID, false)
	assertSessionActive(t, s, otherSID.ID, true)

	if _, err := s.RotateRefreshToken(t.Context(), target.RefreshToken, testRefreshTTL); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("refreshing a revoked session: err = %v, want ErrInvalidRefreshToken", err)
	}

	if _, err := s.RotateRefreshToken(t.Context(), otherSID.RefreshToken, testRefreshTTL); err != nil {
		t.Fatalf("refreshing an unaffected session: %v", err)
	}
}

func TestRevokeOIDCLoginSessionsBySubject(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username, subject := mustCreateOIDCUser(t, s)
	otherUser, _ := mustCreateOIDCUser(t, s)

	withSID := mustCreateLoginSession(t, s, username, uniqueName("sid"))
	withoutSID := mustCreateLoginSession(t, s, username, "")
	otherUsers := mustCreateLoginSession(t, s, otherUser, "")

	revoked, err := s.RevokeOIDCLoginSessions(t.Context(), subject, "", time.Now())
	if err != nil {
		t.Fatalf("RevokeOIDCLoginSessions: %v", err)
	}

	if revoked != 2 {
		t.Fatalf("revoked = %d, want 2", revoked)
	}

	assertSessionActive(t, s, withSID.ID, false)
	assertSessionActive(t, s, withoutSID.ID, false)
	assertSessionActive(t, s, otherUsers.ID, true)
}

func TestRevokeOIDCLoginSessionsSubjectAndSID(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username, subject := mustCreateOIDCUser(t, s)
	otherUser, _ := mustCreateOIDCUser(t, s)
	sid := uniqueName("sid")

	mine := mustCreateLoginSession(t, s, username, sid)
	theirs := mustCreateLoginSession(t, s, otherUser, sid)

	if _, err := s.RevokeOIDCLoginSessions(t.Context(), subject, sid, time.Now()); err != nil {
		t.Fatalf("RevokeOIDCLoginSessions: %v", err)
	}

	assertSessionActive(t, s, mine.ID, false)
	assertSessionActive(t, s, theirs.ID, true)
}

// TestRevokeOIDCLoginSessionsIssuedBefore covers a replayed logout token: it
// mustn't end a session started after the logout it announced.
func TestRevokeOIDCLoginSessionsIssuedBefore(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username, subject := mustCreateOIDCUser(t, s)
	session := mustCreateLoginSession(t, s, username, "")

	revoked, err := s.RevokeOIDCLoginSessions(t.Context(), subject, "", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("RevokeOIDCLoginSessions: %v", err)
	}

	if revoked != 0 {
		t.Fatalf("revoked = %d, want 0", revoked)
	}

	assertSessionActive(t, s, session.ID, true)
}

func TestRevokeOIDCLoginSessionsNothingToRevoke(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	tests := []struct {
		name    string
		subject string
		sid     string
		wantErr bool
	}{
		{name: "unknown subject", subject: uniqueName("unknown-subject")},
		{name: "unknown sid", sid: uniqueName("unknown-sid")},
		{name: "neither subject nor sid", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			revoked, err := s.RevokeOIDCLoginSessions(t.Context(), tc.subject, tc.sid, time.Now())
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}

			if revoked != 0 {
				t.Fatalf("revoked = %d, want 0", revoked)
			}
		})
	}
}
