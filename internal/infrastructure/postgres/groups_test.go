package postgres

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestListGroupNames(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	id, _ := mustCreateClaimGroup(t, s, domain.Permissions{IsAdmin: true})

	got, err := s.ListGroupNames(t.Context())
	if err != nil {
		t.Fatalf("ListGroupNames: %v", err)
	}

	i := slices.IndexFunc(got, func(g domain.GroupName) bool { return g.ID == id })
	if i < 0 || got[i].Name == "" {
		t.Fatalf("ListGroupNames() = %+v, want group %s with its name", got, id)
	}

	if !slices.IsSortedFunc(got, func(a, b domain.GroupName) int { return strings.Compare(a.Name, b.Name) }) {
		t.Error("ListGroupNames() isn't sorted by name")
	}
}

func TestDeleteGroupReturnsFormerMembers(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	a, b := mustCreateUser(t, s, domain.Permissions{}), mustCreateUser(t, s, domain.Permissions{})
	mustCreateUser(t, s, domain.Permissions{})

	groupID, claim := mustCreateClaimGroup(t, s, domain.Permissions{})
	mustSyncGroups(t, s, a, claim)
	mustSyncGroups(t, s, b, claim)

	members, err := s.DeleteGroup(t.Context(), groupID)
	if err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}

	slices.Sort(members)

	want := []string{a, b}
	slices.Sort(want)

	if !slices.Equal(members, want) {
		t.Errorf("members = %v, want %v", members, want)
	}

	if _, err := s.DeleteGroup(t.Context(), groupID); !errors.Is(err, domain.ErrGroupNotFound) {
		t.Errorf("deleting again: err = %v, want ErrGroupNotFound", err)
	}
}
