package store

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// migrateOnce runs Migrate once per test binary: parallel tests migrating a
// fresh database concurrently race on creating the same tables.
var (
	migrateOnce sync.Once
	errMigrate  error
)

// newTestStore connects to the database named by TEST_DATABASE_URL,
// skipping the test when it's unset: these tests exercise the actual SQL
// that merges group grants into a user's effective permissions, which a
// pure unit test can't cover.
func newTestStore(t *testing.T) *Store {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}

	s, err := NewStore(context.Background(), dsn)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	t.Cleanup(s.Close)

	migrateOnce.Do(func() { errMigrate = s.Migrate(context.Background()) })

	if errMigrate != nil {
		t.Fatalf("Migrate: %v", errMigrate)
	}

	return s
}

// uniqueName returns prefix plus a random suffix, so reruns against the
// same database never collide on unique usernames/group names/OIDC claims.
func uniqueName(prefix string) string {
	return prefix + "-" + uuid.NewString()[:8]
}

func mustCreateUser(t *testing.T, s *Store, perms Permissions) string {
	t.Helper()

	username := uniqueName("user")
	if _, err := s.CreateUser(context.Background(), username, "pw", perms); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	return username
}

// mustCreateClaimGroup creates a group linked to a fresh OIDC groups-claim
// value and returns its id and that value, so members can be assigned via
// SyncGroupMembershipByOIDCClaims — the only way group membership is set.
func mustCreateClaimGroup(t *testing.T, s *Store, perms Permissions) (uuid.UUID, string) {
	t.Helper()

	name := uniqueName("group")
	claim := "claim-" + name

	g, err := s.CreateGroup(context.Background(), name, perms, claim, "test")
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	return g.ID, claim
}

// mustCreateMap creates a private map (not visible to all) owned by owner.
func mustCreateMap(t *testing.T, s *Store, owner string) uuid.UUID {
	t.Helper()

	m, err := s.CreateMap(context.Background(), uniqueName("map"), "", "", false, false, owner)
	if err != nil {
		t.Fatalf("CreateMap: %v", err)
	}

	return m.UUID
}

func mustSetGroupMapPermission(t *testing.T, s *Store, mapID, groupID uuid.UUID, mp MapPermission) {
	t.Helper()

	if _, err := s.SetGroupMapPermission(context.Background(), mapID, groupID, mp, "test"); err != nil {
		t.Fatalf("SetGroupMapPermission: %v", err)
	}
}

func mustSyncGroups(t *testing.T, s *Store, username string, claims ...string) {
	t.Helper()

	if err := s.SyncGroupMembershipByOIDCClaims(context.Background(), username, claims); err != nil {
		t.Fatalf("SyncGroupMembershipByOIDCClaims: %v", err)
	}
}

func mustGetPermissions(t *testing.T, s *Store, username string) Permissions {
	t.Helper()

	p, err := s.GetPermissions(context.Background(), username)
	if err != nil {
		t.Fatalf("GetPermissions: %v", err)
	}

	return p
}

func mustGetMapPermission(t *testing.T, s *Store, mapID uuid.UUID, username string) MapPermission {
	t.Helper()

	mp, err := s.GetMapPermission(context.Background(), mapID, username)
	if err != nil {
		t.Fatalf("GetMapPermission: %v", err)
	}

	return mp
}

// mapListed reports whether ListMaps, without the bypass, returns mapID to
// username.
func mapListed(t *testing.T, s *Store, username string, mapID uuid.UUID) bool {
	t.Helper()

	maps, err := s.ListMaps(context.Background(), username, false, MapFilter{})
	if err != nil {
		t.Fatalf("ListMaps: %v", err)
	}

	for _, m := range maps {
		if m.UUID == mapID {
			return true
		}
	}

	return false
}

func TestGetPermissionsMergesGroups(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := context.Background()

	user := mustCreateUser(t, s, Permissions{CanCreate: true})
	bystander := mustCreateUser(t, s, Permissions{})

	_, editorsClaim := mustCreateClaimGroup(t, s, Permissions{CanEdit: true})
	_, viewersClaim := mustCreateClaimGroup(t, s, Permissions{CanViewAll: true, CanViewAllVersions: true})

	if got, want := mustGetPermissions(t, s, user), (Permissions{CanCreate: true}); got != want {
		t.Fatalf("before membership: got %+v, want %+v", got, want)
	}

	mustSyncGroups(t, s, user, editorsClaim, viewersClaim)

	want := Permissions{CanCreate: true, CanEdit: true, CanViewAll: true, CanViewAllVersions: true}
	if got := mustGetPermissions(t, s, user); got != want {
		t.Fatalf("with two groups: got %+v, want %+v (personal flags OR'd with every group's)", got, want)
	}

	if got := mustGetPermissions(t, s, bystander); got != (Permissions{}) {
		t.Fatalf("non-member: got %+v, want no permissions", got)
	}

	// Dropping a group on the next login revokes what it granted, without
	// waiting out the cache.
	mustSyncGroups(t, s, user, viewersClaim)

	want = Permissions{CanCreate: true, CanViewAll: true, CanViewAllVersions: true}
	if got := mustGetPermissions(t, s, user); got != want {
		t.Fatalf("after leaving editors: got %+v, want %+v", got, want)
	}

	mustSyncGroups(t, s, user)

	if got, want := mustGetPermissions(t, s, user), (Permissions{CanCreate: true}); got != want {
		t.Fatalf("after leaving all groups: got %+v, want %+v", got, want)
	}

	if _, err := s.GetPermissions(ctx, uniqueName("nobody")); err == nil {
		t.Fatal("GetPermissions for a nonexistent user: want error, got nil")
	}
}

func TestGetPermissionsReflectsGroupChanges(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := context.Background()

	user := mustCreateUser(t, s, Permissions{})
	groupID, claim := mustCreateClaimGroup(t, s, Permissions{})
	mustSyncGroups(t, s, user, claim)

	// Prime the cache with the group granting nothing.
	if got := mustGetPermissions(t, s, user); got != (Permissions{}) {
		t.Fatalf("initial: got %+v, want no permissions", got)
	}

	g, err := s.GetGroup(ctx, groupID)
	if err != nil {
		t.Fatalf("GetGroup: %v", err)
	}

	if _, err := s.UpdateGroup(ctx, groupID, g.Name, Permissions{IsAdmin: true}, claim, "test"); err != nil {
		t.Fatalf("UpdateGroup: %v", err)
	}

	if got := mustGetPermissions(t, s, user); !got.IsAdmin {
		t.Fatalf("after granting group admin: got %+v, want IsAdmin", got)
	}

	if err := s.DeleteGroup(ctx, groupID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}

	if got := mustGetPermissions(t, s, user); got != (Permissions{}) {
		t.Fatalf("after deleting group: got %+v, want no permissions", got)
	}
}

func TestGetMapPermissionMergesGroups(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	owner := mustCreateUser(t, s, Permissions{CanCreate: true})
	user := mustCreateUser(t, s, Permissions{})
	bystander := mustCreateUser(t, s, Permissions{})
	mapID := mustCreateMap(t, s, owner)
	otherMapID := mustCreateMap(t, s, owner)

	groupID, claim := mustCreateClaimGroup(t, s, Permissions{})
	mustSyncGroups(t, s, user, claim)

	// Prime the cache with no grant from any source.
	if got := mustGetMapPermission(t, s, mapID, user); got != (MapPermission{}) {
		t.Fatalf("before any grant: got %+v, want none", got)
	}

	mustSetGroupMapPermission(t, s, mapID, groupID, MapPermission{CanEditGeoObjects: true})

	if _, err := s.SetMapPermission(context.Background(), mapID, user, MapPermission{CanView: true}, owner); err != nil {
		t.Fatalf("SetMapPermission: %v", err)
	}

	want := MapPermission{CanView: true, CanEditGeoObjects: true}
	if got := mustGetMapPermission(t, s, mapID, user); got != want {
		t.Fatalf("direct + group grant: got %+v, want %+v", got, want)
	}

	if got := mustGetMapPermission(t, s, otherMapID, user); got != (MapPermission{}) {
		t.Fatalf("group grant leaked to another map: got %+v", got)
	}

	if got := mustGetMapPermission(t, s, mapID, bystander); got != (MapPermission{}) {
		t.Fatalf("group grant leaked to non-member: got %+v", got)
	}

	if err := s.DeleteMapPermission(context.Background(), mapID, user); err != nil {
		t.Fatalf("DeleteMapPermission: %v", err)
	}

	if got, want := mustGetMapPermission(t, s, mapID, user), (MapPermission{CanEditGeoObjects: true}); got != want {
		t.Fatalf("group grant only: got %+v, want %+v", got, want)
	}

	if err := s.DeleteGroupMapPermission(context.Background(), mapID, groupID); err != nil {
		t.Fatalf("DeleteGroupMapPermission: %v", err)
	}

	if got := mustGetMapPermission(t, s, mapID, user); got != (MapPermission{}) {
		t.Fatalf("after revoking group grant: got %+v, want none", got)
	}
}

func TestListMapsIncludesGroupGrants(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	owner := mustCreateUser(t, s, Permissions{CanCreate: true})
	user := mustCreateUser(t, s, Permissions{})
	bystander := mustCreateUser(t, s, Permissions{})
	mapID := mustCreateMap(t, s, owner)

	groupID, claim := mustCreateClaimGroup(t, s, Permissions{})
	mustSyncGroups(t, s, user, claim)

	if mapListed(t, s, user, mapID) {
		t.Fatal("private map listed for a user with no grant")
	}

	mustSetGroupMapPermission(t, s, mapID, groupID, MapPermission{CanView: true})

	if !mapListed(t, s, user, mapID) {
		t.Fatal("map granted only via group is missing for a member")
	}

	if mapListed(t, s, bystander, mapID) {
		t.Fatal("map granted only via group is listed for a non-member")
	}

	if err := s.DeleteGroupMapPermission(context.Background(), mapID, groupID); err != nil {
		t.Fatalf("DeleteGroupMapPermission: %v", err)
	}

	if mapListed(t, s, user, mapID) {
		t.Fatal("map still listed after revoking the group grant")
	}
}

// TestGetMapPermissionAfterLeavingGroup checks that a member who leaves a
// group (on their next login's membership sync) immediately loses that
// group's per-map grants, the same as GetPermissions does for its global
// flags.
func TestGetMapPermissionAfterLeavingGroup(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	owner := mustCreateUser(t, s, Permissions{CanCreate: true})
	user := mustCreateUser(t, s, Permissions{})
	mapID := mustCreateMap(t, s, owner)

	groupID, claim := mustCreateClaimGroup(t, s, Permissions{})
	mustSetGroupMapPermission(t, s, mapID, groupID, MapPermission{CanDelete: true})
	mustSyncGroups(t, s, user, claim)

	if got := mustGetMapPermission(t, s, mapID, user); !got.CanDelete {
		t.Fatalf("as member: got %+v, want CanDelete", got)
	}

	mustSyncGroups(t, s, user)

	if got := mustGetMapPermission(t, s, mapID, user); got != (MapPermission{}) {
		t.Fatalf("after leaving the group: got %+v, want none", got)
	}
}
