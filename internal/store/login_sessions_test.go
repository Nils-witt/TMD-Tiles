package store

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

var testSessionLifetimes = SessionLifetimes{Max: 2 * time.Hour, Idle: time.Hour}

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

	session, err := s.CreateLoginSession(t.Context(), username, oidcSID, testSessionLifetimes)
	if err != nil {
		t.Fatalf("CreateLoginSession: %v", err)
	}

	return session
}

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

func TestSessionLifetimesValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		lifetimes SessionLifetimes
		wantErr   bool
	}{
		{name: "defaults", lifetimes: DefaultSessionLifetimes},
		{name: "idle equal to max", lifetimes: SessionLifetimes{Max: time.Hour, Idle: time.Hour}},
		{name: "idle longer than max", lifetimes: SessionLifetimes{Max: time.Hour, Idle: 2 * time.Hour}, wantErr: true},
		{name: "zero max", lifetimes: SessionLifetimes{Idle: time.Hour}, wantErr: true},
		{name: "zero idle", lifetimes: SessionLifetimes{Max: time.Hour}, wantErr: true},
		{name: "negative idle", lifetimes: SessionLifetimes{Max: time.Hour, Idle: -time.Minute}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.lifetimes.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSessionLifetimesRefreshTokenExpiry(t *testing.T) {
	t.Parallel()

	lifetimes := SessionLifetimes{Max: 10 * time.Hour, Idle: 2 * time.Hour}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{name: "at sign-in", now: start, want: start.Add(2 * time.Hour)},
		{name: "well within the session", now: start.Add(5 * time.Hour), want: start.Add(7 * time.Hour)},
		{name: "idle would outlive the session", now: start.Add(9 * time.Hour), want: start.Add(10 * time.Hour)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := lifetimes.refreshTokenExpiry(tt.now, start); !got.Equal(tt.want) {
				t.Errorf("refreshTokenExpiry() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestCreateLoginSessionAndRotate(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username := mustCreateUser(t, s, Permissions{})
	session := mustCreateLoginSession(t, s, username, "")

	assertSessionActive(t, s, session.ID, true)

	rotated, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testSessionLifetimes)
	if err != nil {
		t.Fatalf("RotateRefreshToken: %v", err)
	}

	if rotated.Username != username || rotated.SessionID != session.ID {
		t.Fatalf("rotated = (%q, %s), want (%q, %s)", rotated.Username, rotated.SessionID, username, session.ID)
	}

	if _, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testSessionLifetimes); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("reusing a rotated refresh token: err = %v, want ErrInvalidRefreshToken", err)
	}
}

func TestCreateLoginSessionExpiry(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	before := time.Now()
	session := mustCreateLoginSession(t, s, mustCreateUser(t, s, Permissions{}), "")

	if got := session.ExpiresAt.Sub(before); got < testSessionLifetimes.Max || got > testSessionLifetimes.Max+time.Minute {
		t.Errorf("session expires %s after creation, want about %s", got, testSessionLifetimes.Max)
	}

	if got := session.RefreshTokenExpiresAt.Sub(before); got < testSessionLifetimes.Idle || got > testSessionLifetimes.Idle+time.Minute {
		t.Errorf("refresh token expires %s after creation, want about %s", got, testSessionLifetimes.Idle)
	}
}

// TestRotateRefreshTokenPastMaxLifetime covers a session refreshed in time but
// for longer than lifetimes.Max.
func TestRotateRefreshTokenPastMaxLifetime(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	session := mustCreateLoginSession(t, s, mustCreateUser(t, s, Permissions{}), "")

	mustExec(t, s, `UPDATE login_sessions SET created_at = ? WHERE id = ?`,
		time.Now().Add(-testSessionLifetimes.Max-time.Minute), session.ID)

	if _, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testSessionLifetimes); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("rotating past the max lifetime: err = %v, want ErrInvalidRefreshToken", err)
	}
}

// TestRotateRefreshTokenNearMaxLifetime checks that the replacement token
// and the session end stop at the session's max lifetime.
func TestRotateRefreshTokenNearMaxLifetime(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	session := mustCreateLoginSession(t, s, mustCreateUser(t, s, Permissions{}), "")
	startedAt := time.Now().Add(-testSessionLifetimes.Max + 10*time.Minute)

	mustExec(t, s, `UPDATE login_sessions SET created_at = ? WHERE id = ?`, startedAt, session.ID)

	rotated, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testSessionLifetimes)
	if err != nil {
		t.Fatalf("RotateRefreshToken: %v", err)
	}

	sessionEnd := startedAt.Add(testSessionLifetimes.Max)
	if !rotated.ExpiresAt.Round(time.Millisecond).Equal(sessionEnd.Round(time.Millisecond)) {
		t.Errorf("replacement expires at %s, want the session end %s", rotated.ExpiresAt, sessionEnd)
	}

	if !rotated.SessionExpiresAt.Round(time.Millisecond).Equal(sessionEnd.Round(time.Millisecond)) {
		t.Errorf("SessionExpiresAt = %s, want %s", rotated.SessionExpiresAt, sessionEnd)
	}
}

func TestRevokeLoginSession(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username := mustCreateUser(t, s, Permissions{})
	session := mustCreateLoginSession(t, s, username, "")
	other := mustCreateLoginSession(t, s, username, "")

	rotated, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testSessionLifetimes)
	if err != nil {
		t.Fatalf("RotateRefreshToken: %v", err)
	}

	// The already-rotated token still names the session.
	got, err := s.RevokeLoginSession(t.Context(), session.RefreshToken)
	if err != nil {
		t.Fatalf("RevokeLoginSession: %v", err)
	}

	if got != username {
		t.Errorf("RevokeLoginSession() username = %q, want %q", got, username)
	}

	assertSessionActive(t, s, session.ID, false)
	assertSessionActive(t, s, other.ID, true)

	if _, err := s.RotateRefreshToken(t.Context(), rotated.Token, testSessionLifetimes); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("rotating a token of a signed-out session: err = %v, want ErrInvalidRefreshToken", err)
	}

	if _, err := s.RevokeLoginSession(t.Context(), session.RefreshToken); err != nil {
		t.Fatalf("signing out twice: %v", err)
	}
}

func TestRevokeLoginSessionUnknownToken(t *testing.T) {
	t.Parallel()

	if _, err := newTestStore(t).RevokeLoginSession(t.Context(), "unknown"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("RevokeLoginSession(unknown) err = %v, want ErrInvalidRefreshToken", err)
	}
}

func TestLoginSessionActiveUnknown(t *testing.T) {
	t.Parallel()

	assertSessionActive(t, newTestStore(t), uuid.New(), false)
}

// TestRotateLegacyRefreshToken covers a refresh token issued before login
// sessions existed.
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

	rotated, err := s.RotateRefreshToken(t.Context(), legacy, testSessionLifetimes)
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

	signedOut, err := s.RevokeOIDCLoginSessions(t.Context(), "", sid, time.Now())
	if err != nil {
		t.Fatalf("RevokeOIDCLoginSessions: %v", err)
	}

	if !slices.Equal(signedOut, []string{username}) {
		t.Fatalf("signed out %v, want [%s]", signedOut, username)
	}

	assertSessionActive(t, s, target.ID, false)
	assertSessionActive(t, s, sameSID.ID, false)
	assertSessionActive(t, s, otherSID.ID, true)

	if _, err := s.RotateRefreshToken(t.Context(), target.RefreshToken, testSessionLifetimes); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("refreshing a revoked session: err = %v, want ErrInvalidRefreshToken", err)
	}

	if _, err := s.RotateRefreshToken(t.Context(), otherSID.RefreshToken, testSessionLifetimes); err != nil {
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

	signedOut, err := s.RevokeOIDCLoginSessions(t.Context(), subject, "", time.Now())
	if err != nil {
		t.Fatalf("RevokeOIDCLoginSessions: %v", err)
	}

	if !slices.Equal(signedOut, []string{username}) {
		t.Fatalf("signed out %v, want [%s]", signedOut, username)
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

// TestRevokeOIDCLoginSessionsIssuedBefore covers a replayed logout token.
func TestRevokeOIDCLoginSessionsIssuedBefore(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username, subject := mustCreateOIDCUser(t, s)
	session := mustCreateLoginSession(t, s, username, "")

	// The account is still signed out: its provider access tokens are
	// revoked, whatever its login sessions.
	signedOut, err := s.RevokeOIDCLoginSessions(t.Context(), subject, "", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("RevokeOIDCLoginSessions: %v", err)
	}

	if !slices.Equal(signedOut, []string{username}) {
		t.Fatalf("signed out %v, want [%s]", signedOut, username)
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

			signedOut, err := s.RevokeOIDCLoginSessions(t.Context(), tc.subject, tc.sid, time.Now())
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}

			if len(signedOut) != 0 {
				t.Fatalf("signed out %v, want none", signedOut)
			}
		})
	}
}
