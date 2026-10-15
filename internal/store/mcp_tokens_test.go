package store

import (
	"errors"
	"reflect"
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

func TestMCPTokenGrantsNormalized(t *testing.T) {
	t.Parallel()

	a := uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	b := uuid.MustParse("00000000-0000-0000-0000-00000000000b")

	tests := []struct {
		name     string
		in       MCPTokenGrants
		expected MCPTokenGrants
	}{
		{
			name:     "zero value grants nothing",
			in:       MCPTokenGrants{},
			expected: MCPTokenGrants{MapIDs: []uuid.UUID{}},
		},
		{
			name: "write and delete imply read",
			in: MCPTokenGrants{
				Maps:       MCPTokenAccess{Write: true},
				Layers:     MCPTokenAccess{Delete: true},
				GeoObjects: MCPTokenAccess{Read: true},
			},
			expected: MCPTokenGrants{
				Maps:       MCPTokenAccess{Read: true, Write: true},
				Layers:     MCPTokenAccess{Read: true, Delete: true},
				GeoObjects: MCPTokenAccess{Read: true},
				MapIDs:     []uuid.UUID{},
			},
		},
		{
			name:     "map list is sorted and deduplicated",
			in:       MCPTokenGrants{MapIDs: []uuid.UUID{b, a, b}},
			expected: MCPTokenGrants{MapIDs: []uuid.UUID{a, b}},
		},
		{
			name:     "all maps drops the map list",
			in:       MCPTokenGrants{AllMaps: true, CreateMaps: true, MapIDs: []uuid.UUID{a}},
			expected: MCPTokenGrants{AllMaps: true, CreateMaps: true, MapIDs: []uuid.UUID{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.in.normalized(); !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("normalized() = %+v, want %+v", got, tt.expected)
			}
		})
	}
}

func TestMCPTokenGrantsMapAllowed(t *testing.T) {
	t.Parallel()

	listed := uuid.New()

	tests := []struct {
		name     string
		grants   MCPTokenGrants
		mapID    uuid.UUID
		expected bool
	}{
		{name: "listed map", grants: MCPTokenGrants{MapIDs: []uuid.UUID{listed}}, mapID: listed, expected: true},
		{name: "unlisted map", grants: MCPTokenGrants{MapIDs: []uuid.UUID{listed}}, mapID: uuid.New(), expected: false},
		{name: "no maps", grants: MCPTokenGrants{}, mapID: listed, expected: false},
		{name: "all maps", grants: MCPTokenGrants{AllMaps: true}, mapID: uuid.New(), expected: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.grants.MapAllowed(tt.mapID); got != tt.expected {
				t.Errorf("MapAllowed() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestMCPTokenLifecycle(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})
	other := mustCreateUser(t, s, Permissions{})

	rec, token, err := s.CreateMCPToken(t.Context(), owner, MCPTokenSpec{Name: "laptop"})
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	if rec.Hint != mcpTokenHint(token) || rec.TokenHash == token {
		t.Errorf("record %+v exposes or misdescribes the token", rec)
	}

	resolved, err := s.ResolveMCPToken(t.Context(), token)
	if err != nil || resolved.Username != owner {
		t.Fatalf("ResolveMCPToken() = %+v, %v, want a token of %q", resolved, err, owner)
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

func TestCreateMCPTokenGrants(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})
	mapID := mustCreateMap(t, s, owner)

	grants := MCPTokenGrants{Layers: MCPTokenAccess{Write: true}, MapIDs: []uuid.UUID{mapID, mapID}}
	want := MCPTokenGrants{Layers: MCPTokenAccess{Read: true, Write: true}, MapIDs: []uuid.UUID{mapID}}

	rec, token, err := s.CreateMCPToken(t.Context(), owner, MCPTokenSpec{Name: "layers", Grants: grants})
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	if !reflect.DeepEqual(rec.Grants, want) {
		t.Errorf("created grants = %+v, want %+v", rec.Grants, want)
	}

	resolved, err := s.ResolveMCPToken(t.Context(), token)
	if err != nil || resolved.ID != rec.ID || !reflect.DeepEqual(resolved.Grants, want) {
		t.Errorf("ResolveMCPToken() = %+v, %v, want %s with grants %+v", resolved, err, rec.ID, want)
	}

	list, err := s.ListMCPTokens(t.Context(), owner)
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0].Grants, want) {
		t.Errorf("ListMCPTokens() = %+v, %v, want one token with grants %+v", list, err, want)
	}
}

func TestResolveMCPTokenRejects(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})

	past := time.Now().Add(-time.Minute)

	_, expired, err := s.CreateMCPToken(t.Context(), owner, MCPTokenSpec{Name: "expired", ExpiresAt: &past})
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

	if _, _, err := s.CreateMCPToken(t.Context(), uniqueName("missing"), MCPTokenSpec{Name: "x"}); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown user: error = %v, want ErrUserNotFound", err)
	}

	unknownMap := MCPTokenSpec{Name: "x", Grants: MCPTokenGrants{MapIDs: []uuid.UUID{uuid.New()}}}
	if _, _, err := s.CreateMCPToken(t.Context(), owner, unknownMap); !errors.Is(err, ErrMCPTokenMapNotFound) {
		t.Errorf("unknown map: error = %v, want ErrMCPTokenMapNotFound", err)
	}

	for i := range MaxMCPTokensPerUser {
		if _, _, err := s.CreateMCPToken(t.Context(), owner, MCPTokenSpec{Name: "t"}); err != nil {
			t.Fatalf("CreateMCPToken #%d: %v", i, err)
		}
	}

	if _, _, err := s.CreateMCPToken(t.Context(), owner, MCPTokenSpec{Name: "one too many"}); !errors.Is(err, ErrTooManyMCPTokens) {
		t.Errorf("over the limit: error = %v, want ErrTooManyMCPTokens", err)
	}
}

func TestAddMCPTokenMap(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, Permissions{})
	mapID := mustCreateMap(t, s, owner)

	scoped, token, err := s.CreateMCPToken(t.Context(), owner, MCPTokenSpec{Name: "scoped"})
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	all, _, err := s.CreateMCPToken(t.Context(), owner, MCPTokenSpec{Name: "all", Grants: MCPTokenGrants{AllMaps: true}})
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}

	// Resolve once so the token is cached: adding a map must still show.
	if _, err := s.ResolveMCPToken(t.Context(), token); err != nil {
		t.Fatalf("ResolveMCPToken: %v", err)
	}

	for range 2 { // the second add is a no-op
		if err := s.AddMCPTokenMap(t.Context(), scoped.ID, mapID); err != nil {
			t.Fatalf("AddMCPTokenMap: %v", err)
		}
	}

	resolved, err := s.ResolveMCPToken(t.Context(), token)
	if err != nil || !reflect.DeepEqual(resolved.Grants.MapIDs, []uuid.UUID{mapID}) {
		t.Errorf("after adding a map: ResolveMCPToken() = %+v, %v, want map list [%s]", resolved, err, mapID)
	}

	if err := s.AddMCPTokenMap(t.Context(), scoped.ID, uuid.New()); !errors.Is(err, ErrMCPTokenMapNotFound) {
		t.Errorf("unknown map: error = %v, want ErrMCPTokenMapNotFound", err)
	}

	if err := s.AddMCPTokenMap(t.Context(), all.ID, mapID); !errors.Is(err, ErrMCPTokenNotFound) {
		t.Errorf("all-maps token: error = %v, want ErrMCPTokenNotFound", err)
	}

	if err := s.RevokeMCPToken(t.Context(), owner, scoped.ID); err != nil {
		t.Fatalf("RevokeMCPToken: %v", err)
	}

	if err := s.AddMCPTokenMap(t.Context(), scoped.ID, mapID); !errors.Is(err, ErrMCPTokenNotFound) {
		t.Errorf("revoked token: error = %v, want ErrMCPTokenNotFound", err)
	}
}
