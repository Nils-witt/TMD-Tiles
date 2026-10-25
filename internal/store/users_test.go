package store

import (
	"slices"
	"testing"
)

func TestListLocalUsernames(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	local := mustCreateUser(t, s, Permissions{})
	oidcUser, _ := mustCreateOIDCUser(t, s)

	if err := s.EnsureSyncUser(t.Context()); err != nil {
		t.Fatalf("EnsureSyncUser: %v", err)
	}

	got, err := s.ListLocalUsernames(t.Context())
	if err != nil {
		t.Fatalf("ListLocalUsernames: %v", err)
	}

	tests := []struct {
		name     string
		username string
		want     bool
	}{
		{name: "local account is listed", username: local, want: true},
		{name: "OIDC account is not listed", username: oidcUser, want: false},
		{name: "sync account is not listed", username: SyncUsername, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if listed := slices.Contains(got, tt.username); listed != tt.want {
				t.Errorf("ListLocalUsernames() contains %q = %v, want %v", tt.username, listed, tt.want)
			}
		})
	}
}

func TestListUsernames(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	a, b := mustCreateUser(t, s, Permissions{IsAdmin: true}), mustCreateUser(t, s, Permissions{})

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
	owner, other := mustCreateUser(t, s, Permissions{}), mustCreateUser(t, s, Permissions{})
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
