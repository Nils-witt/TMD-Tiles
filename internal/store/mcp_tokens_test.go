package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewMCPTokenValue(t *testing.T) {
	t.Parallel()

	a, err := newMCPTokenValue()
	if err != nil {
		t.Fatalf("newMCPTokenValue: %v", err)
	}

	b, err := newMCPTokenValue()
	if err != nil {
		t.Fatalf("newMCPTokenValue: %v", err)
	}

	if !strings.HasPrefix(a, MCPTokenPrefix) {
		t.Errorf("token %q lacks prefix %q", a, MCPTokenPrefix)
	}

	// 32 random bytes are 43 unpadded base64 characters.
	if got, want := len(a), len(MCPTokenPrefix)+43; got != want {
		t.Errorf("token length = %d, want %d", got, want)
	}

	if a == b {
		t.Error("two tokens are identical")
	}
}

func TestHashMCPToken(t *testing.T) {
	t.Parallel()

	const token = MCPTokenPrefix + "abc"

	if got, again := hashMCPToken(token), hashMCPToken(token); got != again {
		t.Error("hash isn't deterministic")
	}

	if hashMCPToken(token) == hashMCPToken(token+"d") {
		t.Error("different tokens hash alike")
	}

	if strings.Contains(hashMCPToken(token), "abc") {
		t.Error("hash contains the token")
	}
}

func TestMCPTokenHint(t *testing.T) {
	t.Parallel()

	if got, want := mcpTokenHint(MCPTokenPrefix+"0123456789wxyz"), MCPTokenPrefix+"…wxyz"; got != want {
		t.Errorf("mcpTokenHint() = %q, want %q", got, want)
	}
}

func TestMCPTokenLifecycle(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})
	other := mustCreateUser(t, s, Permissions{})

	rec, token, err := s.CreateMCPToken(t.Context(), owner, "laptop", nil)
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	if rec.Hint != mcpTokenHint(token) || rec.TokenHash == token {
		t.Errorf("record %+v exposes or misdescribes the token", rec)
	}

	username, err := s.ResolveMCPToken(t.Context(), token)
	if err != nil || username != owner {
		t.Fatalf("ResolveMCPToken() = %q, %v, want %q", username, err, owner)
	}

	list, err := s.ListMCPTokens(t.Context(), owner)
	if err != nil || len(list) != 1 || list[0].ID != rec.ID {
		t.Fatalf("ListMCPTokens() = %+v, %v, want just %s", list, err, rec.ID)
	}

	if err := s.RevokeMCPToken(t.Context(), other, rec.ID); !errors.Is(err, ErrMCPTokenNotFound) {
		t.Errorf("revoking someone else's token: error = %v, want ErrMCPTokenNotFound", err)
	}

	if err := s.RevokeMCPToken(t.Context(), owner, rec.ID); err != nil {
		t.Fatalf("RevokeMCPToken: %v", err)
	}

	// Revocation must take effect at once, despite the resolution cache.
	if _, err := s.ResolveMCPToken(t.Context(), token); !errors.Is(err, ErrInvalidMCPToken) {
		t.Errorf("revoked token: error = %v, want ErrInvalidMCPToken", err)
	}

	if err := s.RevokeMCPToken(t.Context(), owner, rec.ID); !errors.Is(err, ErrMCPTokenNotFound) {
		t.Errorf("revoking twice: error = %v, want ErrMCPTokenNotFound", err)
	}
}

func TestResolveMCPTokenRejects(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})

	past := time.Now().Add(-time.Minute)

	_, expired, err := s.CreateMCPToken(t.Context(), owner, "expired", &past)
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	tests := []struct {
		name  string
		token string
	}{
		{name: "expired", token: expired},
		{name: "unknown", token: MCPTokenPrefix + uuid.NewString()},
		{name: "not an mcp token", token: "eyJhbGciOiJIUzI1NiJ9.e30.x"}, //nolint:gosec // G101: a dummy JWT, not a credential
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, err := s.ResolveMCPToken(t.Context(), tc.token); !errors.Is(err, ErrInvalidMCPToken) {
				t.Errorf("ResolveMCPToken() error = %v, want ErrInvalidMCPToken", err)
			}
		})
	}
}

func TestCreateMCPTokenLimits(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})

	if _, _, err := s.CreateMCPToken(t.Context(), uniqueName("missing"), "x", nil); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown user: error = %v, want ErrUserNotFound", err)
	}

	for i := range MaxMCPTokensPerUser {
		if _, _, err := s.CreateMCPToken(t.Context(), owner, "t", nil); err != nil {
			t.Fatalf("CreateMCPToken #%d: %v", i, err)
		}
	}

	if _, _, err := s.CreateMCPToken(t.Context(), owner, "one too many", nil); !errors.Is(err, ErrTooManyMCPTokens) {
		t.Errorf("over the limit: error = %v, want ErrTooManyMCPTokens", err)
	}
}
