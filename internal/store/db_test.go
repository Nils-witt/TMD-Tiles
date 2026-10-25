package store

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

//nolint:paralleltest // signs out every local account, which must not overlap another test's login session
func TestRetirePasswordLogins(t *testing.T) {
	s := newTestStore(t)
	local := mustCreateUser(t, s, Permissions{})
	oidcUser, _ := mustCreateOIDCUser(t, s)
	localSession := mustCreateLoginSession(t, s, local, "")
	oidcSession := mustCreateLoginSession(t, s, oidcUser, "")

	// Recreate the column Migrate has already dropped, so retirement runs.
	mustExec(t, s, `ALTER TABLE users ADD COLUMN IF NOT EXISTS password_hash text NOT NULL DEFAULT ''`)
	t.Cleanup(func() {
		if err := s.db.Exec(`ALTER TABLE users DROP COLUMN IF EXISTS password_hash`).Error; err != nil {
			t.Errorf("drop password_hash: %v", err)
		}
	})

	if err := retirePasswordLogins(s.db.WithContext(t.Context())); err != nil {
		t.Fatalf("retirePasswordLogins: %v", err)
	}

	assertSessionActive(t, s, localSession.ID, false)
	assertSessionActive(t, s, oidcSession.ID, true)

	if _, err := s.RotateRefreshToken(t.Context(), localSession.RefreshToken, testSessionLifetimes); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Errorf("local account's refresh token: err = %v, want ErrInvalidRefreshToken", err)
	}

	if _, err := s.RotateRefreshToken(t.Context(), oidcSession.RefreshToken, testSessionLifetimes); err != nil {
		t.Errorf("OIDC account's refresh token: %v", err)
	}
}

func TestIsPgErrCode(t *testing.T) {
	t.Parallel()

	uniqueViolation := &pgconn.PgError{Code: "23505"}

	tests := []struct {
		name string
		err  error
		code string
		want bool
	}{
		{name: "matching code", err: uniqueViolation, code: "23505", want: true},
		{name: "wrapped matching code", err: fmt.Errorf("insert: %w", uniqueViolation), code: "23505", want: true},
		{name: "different code", err: uniqueViolation, code: "23503", want: false},
		{name: "non-pg error", err: errors.New("boom"), code: "23505", want: false},
		{name: "nil error", err: nil, code: "23505", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := isPgErrCode(tc.err, tc.code); got != tc.want {
				t.Errorf("isPgErrCode() = %v, want %v", got, tc.want)
			}
		})
	}
}
