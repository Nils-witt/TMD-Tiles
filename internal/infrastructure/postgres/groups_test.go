package postgres

import (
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
