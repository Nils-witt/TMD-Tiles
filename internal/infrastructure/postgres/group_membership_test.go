package postgres

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestDiffIDs(t *testing.T) {
	t.Parallel()

	a, b, c := uuid.New(), uuid.New(), uuid.New()

	tests := []struct {
		name        string
		prev, next  []uuid.UUID
		wantAdded   []uuid.UUID
		wantRemoved []uuid.UUID
	}{
		{name: "unchanged", prev: []uuid.UUID{a, b}, next: []uuid.UUID{b, a}},
		{name: "first sync", next: []uuid.UUID{a}, wantAdded: []uuid.UUID{a}},
		{name: "left every group", prev: []uuid.UUID{a}, wantRemoved: []uuid.UUID{a}},
		{name: "swapped one", prev: []uuid.UUID{a, b}, next: []uuid.UUID{a, c}, wantAdded: []uuid.UUID{c}, wantRemoved: []uuid.UUID{b}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			added, removed := diffIDs(tt.prev, tt.next)
			if !slices.Equal(added, tt.wantAdded) || !slices.Equal(removed, tt.wantRemoved) {
				t.Errorf("diffIDs() = (%v, %v), want (%v, %v)", added, removed, tt.wantAdded, tt.wantRemoved)
			}
		})
	}
}

func TestSyncGroupMembershipByOIDCClaimsAudited(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username := mustCreateUser(t, s, domain.Permissions{})
	_, adminClaim := mustCreateClaimGroup(t, s, domain.Permissions{IsAdmin: true})
	otherClaim := uniqueName("other")

	mustSyncGroups(t, s, username, adminClaim)
	mustSyncGroups(t, s, username, adminClaim) // unchanged: no entry
	mustSyncGroups(t, s, username, otherClaim)

	want := []string{"sync_groups", "grant_admin", "sync_groups", "revoke_admin"}
	if got := userAuditActions(t, s, username); !slices.Equal(got, want) {
		t.Errorf("audit actions = %q, want %q", got, want)
	}
}
