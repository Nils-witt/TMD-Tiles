package postgres

import (
	"slices"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestListUsernames(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	a, b := mustCreateUser(t, s, domain.Permissions{IsAdmin: true}), mustCreateUser(t, s, domain.Permissions{})

	got, err := s.ListUsernames(t.Context())
	if err != nil {
		t.Fatalf("ListUsernames: %v", err)
	}

	if !slices.Contains(got, a) || !slices.Contains(got, b) {
		t.Errorf("ListUsernames() misses %q or %q", a, b)
	}

	if !slices.IsSorted(got) {
		t.Error("ListUsernames() isn't sorted")
	}
}

func TestOwnsAnyMap(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner, other := mustCreateUser(t, s, domain.Permissions{}), mustCreateUser(t, s, domain.Permissions{})
	mustCreateMap(t, s, owner)

	for username, want := range map[string]bool{owner: true, other: false, "no-such-user": false} {
		got, err := s.OwnsAnyMap(t.Context(), username)
		if err != nil {
			t.Fatalf("OwnsAnyMap(%q): %v", username, err)
		}

		if got != want {
			t.Errorf("OwnsAnyMap(%q) = %v, want %v", username, got, want)
		}
	}
}
