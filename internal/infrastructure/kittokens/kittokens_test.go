package kittokens

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/tokens"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

const (
	subjectCreator = "sub-creator"
	subjectViewer  = "sub-viewer"
	subjectBroken  = "sub-broken"
)

var errStoreDown = errors.New("database down")

// fakeStore knows two accounts: one that may create maps and one that may
// not. subjectBroken fails.
type fakeStore struct{}

func (fakeStore) FindUserByOIDCSubject(_ context.Context, subject string) (string, error) {
	switch subject {
	case subjectCreator:
		return "creator", nil
	case subjectViewer:
		return "viewer", nil
	case subjectBroken:
		return "", errStoreDown
	default:
		return "", domain.ErrUserNotFound
	}
}

func (fakeStore) GetPermissions(_ context.Context, username string) (domain.Permissions, error) {
	return domain.Permissions{CanCreate: username == "creator"}, nil
}

var visibleMap = uuid.MustParse("019a0000-0000-7000-8000-000000000001")

func onlyVisibleMap(_ context.Context, _ string, id uuid.UUID) (bool, error) {
	return id == visibleMap, nil
}

func TestAuthorizerHeld(t *testing.T) {
	t.Parallel()

	a := NewAuthorizer(fakeStore{}, onlyVisibleMap)
	granted := []string{domain.ScopeMapsRead, domain.ScopeCreateMaps, domain.MapScope(visibleMap)}

	tests := []struct {
		name    string
		owner   string
		want    []string
		wantErr error
	}{
		{name: "creator holds all", owner: subjectCreator, want: granted},
		{name: "viewer loses maps:create", owner: subjectViewer, want: []string{domain.ScopeMapsRead, domain.MapScope(visibleMap)}},
		{name: "unknown owner is unauthenticated", owner: "sub-gone", wantErr: tokens.ErrUnauthenticated},
		{name: "store failure", owner: subjectBroken, wantErr: errStoreDown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := a.Held(t.Context(), tt.owner, granted)
			if !errors.Is(err, tt.wantErr) || !slices.Equal(got, tt.want) {
				t.Errorf("Held = %v, %v; want %v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestAuthorizerCheckGrant(t *testing.T) {
	t.Parallel()

	a := NewAuthorizer(fakeStore{}, onlyVisibleMap)

	tests := []struct {
		name    string
		scope   string
		wantErr error
	}{
		{name: "area scope", scope: domain.ScopeLayersWrite},
		{name: "visible map", scope: domain.MapScope(visibleMap)},
		{name: "hidden map", scope: domain.MapScope(uuid.New()), wantErr: tokens.ErrInvalid},
		{name: "no uuid", scope: "map:nope", wantErr: tokens.ErrInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := a.CheckGrant(t.Context(), subjectViewer, tt.scope); !errors.Is(err, tt.wantErr) {
				t.Errorf("CheckGrant(%q) = %v, want %v", tt.scope, err, tt.wantErr)
			}
		})
	}
}

func TestAuthorizerCheckGrantsBoundsMaps(t *testing.T) {
	t.Parallel()

	scopes := make([]string, 0, MaxMapScopes+1)
	for range MaxMapScopes + 1 {
		scopes = append(scopes, domain.MapScope(uuid.New()))
	}

	a := NewAuthorizer(fakeStore{}, onlyVisibleMap)

	if err := a.CheckGrants(t.Context(), subjectViewer, scopes[:MaxMapScopes]); err != nil {
		t.Errorf("%d maps: %v, want accepted", MaxMapScopes, err)
	}

	if err := a.CheckGrants(t.Context(), subjectViewer, scopes); !errors.Is(err, tokens.ErrInvalid) {
		t.Errorf("%d maps: %v, want ErrInvalid", len(scopes), err)
	}
}
