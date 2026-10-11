package store

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword(t *testing.T) {
	t.Parallel()

	hash, err := hashPassword("s3cret")
	if err != nil {
		t.Fatalf("hashPassword: %v", err)
	}

	if hash == "s3cret" {
		t.Fatal("hashPassword returned the plaintext password unchanged")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("s3cret")); err != nil {
		t.Fatalf("hash does not verify against the original password: %v", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("wrong")); err == nil {
		t.Fatal("hash verified against the wrong password")
	}

	// bcrypt salts each hash, so hashing the same password twice must not
	// produce identical output.
	hash2, err := hashPassword("s3cret")
	if err != nil {
		t.Fatalf("hashPassword: %v", err)
	}

	if hash == hash2 {
		t.Fatal("hashPassword produced identical hashes for two calls with the same password")
	}
}

func TestAuthenticate(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username := mustCreateUser(t, s, Permissions{})

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	tests := []struct {
		name               string
		ctx                context.Context //nolint:containedctx // each case runs against its own context
		username, password string
		wantErr            error
		wantOtherErr       bool
	}{
		{name: "correct password", ctx: t.Context(), username: username, password: "pw"},
		{name: "wrong password", ctx: t.Context(), username: username, password: "nope", wantErr: ErrInvalidCredentials},
		{name: "unknown username", ctx: t.Context(), username: uniqueName("missing"), password: "pw", wantErr: ErrInvalidCredentials},
		{name: "failed lookup is not reported as bad credentials", ctx: canceled, username: username, password: "pw", wantOtherErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := s.Authenticate(tc.ctx, tc.username, tc.password)

			switch {
			case tc.wantOtherErr:
				if err == nil || errors.Is(err, ErrInvalidCredentials) {
					t.Fatalf("Authenticate() error = %v, want a non-credentials error", err)
				}
			case !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil):
				t.Fatalf("Authenticate() error = %v, want %v", err, tc.wantErr)
			}
		})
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
