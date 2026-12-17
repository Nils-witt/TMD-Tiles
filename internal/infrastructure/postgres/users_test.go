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

func TestUpdateUserTakesEffectDespiteCache(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	user := mustCreateUser(t, s, domain.Permissions{})

	// Warms the cache that the update must not leave behind.
	if got := mustGetPermissions(t, s, user); got != (domain.Permissions{}) {
		t.Fatalf("initial: got %+v, want no permissions", got)
	}

	want := domain.Permissions{CanCreate: true, CanViewAllVersions: true}
	if _, err := s.UpdateUser(t.Context(), user, want); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	if got := mustGetPermissions(t, s, user); got != want {
		t.Fatalf("after granting: got %+v, want %+v", got, want)
	}

	if _, err := s.UpdateUser(t.Context(), user, domain.Permissions{}); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	if got := mustGetPermissions(t, s, user); got != (domain.Permissions{}) {
		t.Fatalf("after revoking: got %+v, want no permissions", got)
	}
}

func TestDeleteUserLeavesNothingForANewAccountOfTheSameName(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, domain.Permissions{CanCreate: true})
	user := mustCreateUser(t, s, domain.Permissions{CanEdit: true})
	mapID := mustCreateMap(t, s, owner)

	if _, err := s.SetMapPermission(t.Context(), mapID, user, domain.MapPermission{CanView: true}, owner); err != nil {
		t.Fatalf("SetMapPermission: %v", err)
	}

	// Warm the caches that the deletion must not leave behind.
	mustGetPermissions(t, s, user)

	if got := mustGetMapPermission(t, s, mapID, user); !got.CanView {
		t.Fatalf("before deletion: got %+v, want CanView", got)
	}

	if err := s.DeleteUser(t.Context(), user); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	// A sign-in provisions the name again, with no permissions.
	if _, err := insertUser(t.Context(), s.db, domain.UserRecord{
		Username: user, OIDCIssuer: "https://idp.example.com", OIDCSubject: uniqueName("subject"),
	}); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	if got := mustGetPermissions(t, s, user); got != (domain.Permissions{}) {
		t.Errorf("new account: got %+v, want no permissions", got)
	}

	if got := mustGetMapPermission(t, s, mapID, user); got != (domain.MapPermission{}) {
		t.Errorf("new account inherited the old grant: got %+v", got)
	}
}
