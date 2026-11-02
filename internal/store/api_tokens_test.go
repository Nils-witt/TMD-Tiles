package store

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCreateAPIToken(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})

	rec, token, err := s.CreateAPIToken(t.Context(), owner, APITokenSpec{Name: "ci", CreatedBy: "an-admin"})
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	if rec.Hint != opaqueTokenHint(APITokenPrefix, token) || rec.TokenHash == token || rec.CreatedBy != "an-admin" {
		t.Errorf("record %+v exposes or misdescribes the token", rec)
	}

	resolved, err := s.ResolveAPIToken(t.Context(), token)
	if err != nil || resolved != (ResolvedAPIToken{ID: rec.ID, Username: owner}) {
		t.Errorf("ResolveAPIToken() = %+v, %v, want token %s of %q", resolved, err, rec.ID, owner)
	}

	list, err := s.ListAPITokens(t.Context(), owner)
	if err != nil || len(list) != 1 || list[0].ID != rec.ID {
		t.Errorf("ListAPITokens() = %+v, %v, want just %s", list, err, rec.ID)
	}
}

func TestRevokeAPIToken(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})
	other := mustCreateUser(t, s, Permissions{})

	rec, token, err := s.CreateAPIToken(t.Context(), owner, APITokenSpec{Name: "ci"})
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	// Fill the resolution cache, which revoking must not leave stale.
	if _, err := s.ResolveAPIToken(t.Context(), token); err != nil {
		t.Fatalf("ResolveAPIToken: %v", err)
	}

	if err := s.RevokeAPIToken(t.Context(), other, rec.ID); !errors.Is(err, ErrAPITokenNotFound) {
		t.Errorf("revoking someone else's token: error = %v, want ErrAPITokenNotFound", err)
	}

	if err := s.RevokeAPIToken(t.Context(), owner, rec.ID); err != nil {
		t.Fatalf("RevokeAPIToken: %v", err)
	}

	if _, err := s.ResolveAPIToken(t.Context(), token); !errors.Is(err, ErrInvalidAPIToken) {
		t.Errorf("revoked token: error = %v, want ErrInvalidAPIToken", err)
	}

	if err := s.RevokeAPIToken(t.Context(), owner, rec.ID); !errors.Is(err, ErrAPITokenNotFound) {
		t.Errorf("revoking twice: error = %v, want ErrAPITokenNotFound", err)
	}

	if list, err := s.ListAPITokens(t.Context(), owner); err != nil || len(list) != 0 {
		t.Errorf("ListAPITokens() after revoking = %+v, %v, want none", list, err)
	}
}

func TestCreateAPITokenUnknownUser(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	_, _, err := s.CreateAPIToken(t.Context(), "nobody-"+uuid.NewString(), APITokenSpec{Name: "x"})
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("CreateAPIToken() error = %v, want ErrUserNotFound", err)
	}
}

func TestResolveAPITokenRejects(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})

	past := time.Now().Add(-time.Minute)

	_, lapsed, err := s.CreateAPIToken(t.Context(), owner, APITokenSpec{Name: "lapsed", ExpiresAt: &past})
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	_, mcpToken, err := s.CreateMCPToken(t.Context(), owner, MCPTokenSpec{Name: "mcp"})
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	tests := []struct {
		name  string
		token string
	}{
		{name: "past its expiry", token: lapsed},
		{name: "unknown", token: APITokenPrefix + uuid.NewString()},
		{name: "an mcp token", token: mcpToken},
		{name: "not an api token", token: "eyJhbGciOiJIUzI1NiJ9.e30.x"}, //nolint:gosec // G101: a dummy JWT, not a credential
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := s.ResolveAPIToken(t.Context(), tt.token); !errors.Is(err, ErrInvalidAPIToken) {
				t.Errorf("ResolveAPIToken() error = %v, want ErrInvalidAPIToken", err)
			}
		})
	}
}

func TestAPITokensDeletedWithUser(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})

	if _, _, err := s.CreateAPIToken(t.Context(), owner, APITokenSpec{Name: "ci"}); err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	if err := s.DeleteUser(t.Context(), owner); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	var remaining int64
	if err := s.db.WithContext(t.Context()).Model(&APITokenRecord{}).Where("username = ?", owner).Count(&remaining).Error; err != nil {
		t.Fatalf("count api tokens: %v", err)
	}

	if remaining != 0 {
		t.Errorf("%d api tokens outlived their user", remaining)
	}
}
