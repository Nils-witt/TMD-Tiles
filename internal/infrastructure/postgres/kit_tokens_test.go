package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"

	"nilswitt.dev/tmd-kit/tokens/mcptoken"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// allowAll is an mcptoken.Authorizer under which every owner holds every
// scope, for tests of the store alone.
type allowAll struct{}

func (allowAll) Held(_ context.Context, _ string, scopes []string) ([]string, error) {
	return scopes, nil
}

func TestAddMCPTokenScope(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	svc, err := mcptoken.New(s.Pool(), mcptoken.Options{
		Service: "tiles", Authorizer: allowAll{},
		Scopes: []mcptoken.Scope{{Name: "maps:read"}, {Name: "maps:*"}, {Name: "map:{id}"}},
	})
	if err != nil {
		t.Fatalf("mcptoken.New: %v", err)
	}

	owner := uniqueName("subject")
	issue := func(scopes ...string) string {
		tok, _, err := svc.Issue(t.Context(), mcptoken.Spec{Owner: owner, Name: "agent", CreatedBy: owner, Scopes: scopes})
		if err != nil {
			t.Fatalf("Issue: %v", err)
		}

		return tok.ID
	}

	listed, allMaps, revoked := issue("maps:read"), issue("maps:*"), issue("maps:read")
	if err := svc.Revoke(t.Context(), owner, revoked); err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	tests := []struct {
		name    string
		tokenID string
		wantErr error
	}{
		{name: "adds the map to a listed token", tokenID: listed},
		{name: "adding it again is fine", tokenID: listed},
		{name: "a token reaching every map is left alone", tokenID: allMaps, wantErr: domain.ErrMCPTokenNotFound},
		{name: "a revoked token is left alone", tokenID: revoked, wantErr: domain.ErrMCPTokenNotFound},
		{name: "an unknown token", tokenID: "019a0000-0000-7000-8000-000000000000", wantErr: domain.ErrMCPTokenNotFound},
	}

	// Sequential: the second case relies on the first.
	for _, tt := range tests {
		if err := s.AddMCPTokenScope(t.Context(), tt.tokenID, "map:m1", "maps:*"); !errors.Is(err, tt.wantErr) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.wantErr)
		}
	}

	list, err := svc.List(t.Context(), owner)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	for _, tok := range list {
		if added := slices.Contains(tok.Scopes, "map:m1"); added != (tok.ID == listed) {
			t.Errorf("token %s has scopes %v; only %s should have gained map:m1", tok.ID, tok.Scopes, listed)
		}
	}
}

func TestEnsureServiceAccount(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := "service:" + uniqueName("ci")

	first, err := s.EnsureServiceAccount(t.Context(), owner, "admin")
	if err != nil {
		t.Fatalf("EnsureServiceAccount: %v", err)
	}

	again, err := s.EnsureServiceAccount(t.Context(), owner, "admin")
	if err != nil {
		t.Fatalf("EnsureServiceAccount again: %v", err)
	}

	if first.Username != owner || first.OIDCSubject != owner || again.ID != first.ID || first.IsAdmin || first.CanViewAll {
		t.Errorf("got %+v then %+v, want one account %s without rights", first, again, owner)
	}

	if username, err := s.FindUserByOIDCSubject(t.Context(), owner); err != nil || username != owner {
		t.Errorf("FindUserByOIDCSubject = %q, %v; want %s", username, err, owner)
	}
}
