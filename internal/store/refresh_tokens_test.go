package store

import (
	"encoding/hex"
	"errors"
	"slices"
	"testing"
)

func TestNewRefreshTokenValue(t *testing.T) {
	t.Parallel()

	a, err := newRefreshTokenValue()
	if err != nil {
		t.Fatalf("newRefreshTokenValue: %v", err)
	}

	if a == "" {
		t.Fatal("newRefreshTokenValue returned an empty token")
	}

	b, err := newRefreshTokenValue()
	if err != nil {
		t.Fatalf("newRefreshTokenValue: %v", err)
	}

	if a == b {
		t.Fatal("newRefreshTokenValue produced the same token twice")
	}
}

func TestHashRefreshToken(t *testing.T) {
	t.Parallel()

	hash := hashRefreshToken("token-a")

	if got, err := hex.DecodeString(hash); err != nil || len(got) != 32 {
		t.Fatalf("hashRefreshToken() = %q, want a 32-byte hex-encoded SHA-256 digest", hash)
	}

	if hashRefreshToken("token-a") != hash {
		t.Fatal("hashRefreshToken is not deterministic for the same input")
	}

	if hashRefreshToken("token-b") == hash {
		t.Fatal("hashRefreshToken produced the same digest for two different tokens")
	}
}

func TestRotateRefreshTokenReuseAudited(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username := mustCreateUser(t, s, Permissions{})
	session := mustCreateLoginSession(t, s, username, "")

	if _, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testSessionLifetimes); err != nil {
		t.Fatalf("RotateRefreshToken: %v", err)
	}

	if _, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testSessionLifetimes); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("reusing a rotated refresh token: err = %v, want ErrInvalidRefreshToken", err)
	}

	if got := userAuditActions(t, s, username); !slices.Equal(got, []string{"reuse_refresh_token"}) {
		t.Errorf("audit actions = %q, want [reuse_refresh_token]", got)
	}

	// After signing out, the old token is simply invalid, not reused.
	if _, err := s.RevokeLoginSession(t.Context(), session.RefreshToken); err != nil {
		t.Fatalf("RevokeLoginSession: %v", err)
	}

	if _, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testSessionLifetimes); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("rotating after sign-out: err = %v, want ErrInvalidRefreshToken", err)
	}

	if got := userAuditActions(t, s, username); len(got) != 1 {
		t.Errorf("audit actions after sign-out = %q, want only the reuse", got)
	}
}
