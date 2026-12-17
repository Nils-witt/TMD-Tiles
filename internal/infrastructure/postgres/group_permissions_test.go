package postgres

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// Parallel tests migrating a fresh database concurrently race on creating the
// same tables.
var (
	migrateOnce sync.Once
	errMigrate  error
)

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

// uniqueName keeps reruns against the same database from colliding.
func uniqueName(prefix string) string {
	return prefix + "-" + uuid.NewString()[:8]
}

func mustExec(t *testing.T, s *Store, sql string, args ...any) {
	t.Helper()

	if _, err := s.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// mustCreateUser inserts an OIDC account with perms.
func mustCreateUser(t *testing.T, s *Store, perms domain.Permissions) string {
	t.Helper()

	u, err := insertUser(t.Context(), s.db, domain.UserRecord{
		Username:            uniqueName("user"),
		OIDCIssuer:          "https://idp.example.com",
		OIDCSubject:         uniqueName("subject"),
		CanCreate:           perms.CanCreate,
		CanEdit:             perms.CanEdit,
		CanDelete:           perms.CanDelete,
		CanEditGeoObjects:   perms.CanEditGeoObjects,
		CanDeleteGeoObjects: perms.CanDeleteGeoObjects,
		CanViewAll:          perms.CanViewAll,
		CanViewAllVersions:  perms.CanViewAllVersions,
		IsAdmin:             perms.IsAdmin,
	})
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	return u.Username
}

// mustCreateClaimGroup links the group to a claim value, since syncing claims
// is the only way to set membership.
func mustCreateClaimGroup(t *testing.T, s *Store, perms domain.Permissions) (uuid.UUID, string) {
	t.Helper()

	name := uniqueName("group")
	claim := "claim-" + name

	g, err := s.CreateGroup(context.Background(), name, perms, claim, "test")
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	return g.ID, claim
}

func mustCreateMap(t *testing.T, s *Store, owner string) uuid.UUID {
	t.Helper()

	m, err := s.CreateMap(context.Background(), domain.NewMap{Name: uniqueName("map"), CreatedBy: owner})
	if err != nil {
		t.Fatalf("CreateMap: %v", err)
	}

	return m.UUID
}

func mustSetGroupMapPermission(t *testing.T, s *Store, mapID, groupID uuid.UUID, mp domain.MapPermission) {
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

func mustGetPermissions(t *testing.T, s *Store, username string) domain.Permissions {
	t.Helper()

	p, err := s.GetPermissions(context.Background(), username)
	if err != nil {
		t.Fatalf("GetPermissions: %v", err)
	}

	return p
}

func mustGetMapPermission(t *testing.T, s *Store, mapID uuid.UUID, username string) domain.MapPermission {
	t.Helper()

	mp, err := s.GetMapPermission(context.Background(), mapID, username)
	if err != nil {
		t.Fatalf("GetMapPermission: %v", err)
	}

	return mp
}

func mapListed(t *testing.T, s *Store, username string, mapID uuid.UUID) bool {
	t.Helper()

	maps, err := s.ListMaps(context.Background(), username, false, domain.MapFilter{})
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

	user := mustCreateUser(t, s, domain.Permissions{CanCreate: true})
	bystander := mustCreateUser(t, s, domain.Permissions{})

	_, editorsClaim := mustCreateClaimGroup(t, s, domain.Permissions{CanEdit: true})
	_, viewersClaim := mustCreateClaimGroup(t, s, domain.Permissions{CanViewAll: true, CanViewAllVersions: true})

	if got, want := mustGetPermissions(t, s, user), (domain.Permissions{CanCreate: true}); got != want {
		t.Fatalf("before membership: got %+v, want %+v", got, want)
	}

	mustSyncGroups(t, s, user, editorsClaim, viewersClaim)

	want := domain.Permissions{CanCreate: true, CanEdit: true, CanViewAll: true, CanViewAllVersions: true}
	if got := mustGetPermissions(t, s, user); got != want {
		t.Fatalf("with two groups: got %+v, want %+v (personal flags OR'd with every group's)", got, want)
	}

	if got := mustGetPermissions(t, s, bystander); got != (domain.Permissions{}) {
		t.Fatalf("non-member: got %+v, want no permissions", got)
	}

	// Dropping a group on the next login revokes what it granted, without
	// waiting out the cache.
	mustSyncGroups(t, s, user, viewersClaim)

	want = domain.Permissions{CanCreate: true, CanViewAll: true, CanViewAllVersions: true}
	if got := mustGetPermissions(t, s, user); got != want {
		t.Fatalf("after leaving editors: got %+v, want %+v", got, want)
	}

	mustSyncGroups(t, s, user)

	if got, want := mustGetPermissions(t, s, user), (domain.Permissions{CanCreate: true}); got != want {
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

	user := mustCreateUser(t, s, domain.Permissions{})
	groupID, claim := mustCreateClaimGroup(t, s, domain.Permissions{})
	mustSyncGroups(t, s, user, claim)

	if got := mustGetPermissions(t, s, user); got != (domain.Permissions{}) {
		t.Fatalf("initial: got %+v, want no permissions", got)
	}

	g, err := s.GetGroup(ctx, groupID)
	if err != nil {
		t.Fatalf("GetGroup: %v", err)
	}

	if _, err := s.UpdateGroup(ctx, groupID, g.Name, domain.Permissions{IsAdmin: true}, claim, "test"); err != nil {
		t.Fatalf("UpdateGroup: %v", err)
	}

	if got := mustGetPermissions(t, s, user); !got.IsAdmin {
		t.Fatalf("after granting group admin: got %+v, want IsAdmin", got)
	}

	if _, err := s.DeleteGroup(ctx, groupID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}

	if got := mustGetPermissions(t, s, user); got != (domain.Permissions{}) {
		t.Fatalf("after deleting group: got %+v, want no permissions", got)
	}
}

func TestGetMapPermissionMergesGroups(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	owner := mustCreateUser(t, s, domain.Permissions{CanCreate: true})
	user := mustCreateUser(t, s, domain.Permissions{})
	bystander := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, owner)
	otherMapID := mustCreateMap(t, s, owner)

	groupID, claim := mustCreateClaimGroup(t, s, domain.Permissions{})
	mustSyncGroups(t, s, user, claim)

	if got := mustGetMapPermission(t, s, mapID, user); got != (domain.MapPermission{}) {
		t.Fatalf("before any grant: got %+v, want none", got)
	}

	mustSetGroupMapPermission(t, s, mapID, groupID, domain.MapPermission{CanEditGeoObjects: true})

	if _, err := s.SetMapPermission(context.Background(), mapID, user, domain.MapPermission{CanView: true}, owner); err != nil {
		t.Fatalf("SetMapPermission: %v", err)
	}

	want := domain.MapPermission{CanView: true, CanEditGeoObjects: true}
	if got := mustGetMapPermission(t, s, mapID, user); got != want {
		t.Fatalf("direct + group grant: got %+v, want %+v", got, want)
	}

	if got := mustGetMapPermission(t, s, otherMapID, user); got != (domain.MapPermission{}) {
		t.Fatalf("group grant leaked to another map: got %+v", got)
	}

	if got := mustGetMapPermission(t, s, mapID, bystander); got != (domain.MapPermission{}) {
		t.Fatalf("group grant leaked to non-member: got %+v", got)
	}

	if err := s.DeleteMapPermission(context.Background(), mapID, user); err != nil {
		t.Fatalf("DeleteMapPermission: %v", err)
	}

	if got, want := mustGetMapPermission(t, s, mapID, user), (domain.MapPermission{CanEditGeoObjects: true}); got != want {
		t.Fatalf("group grant only: got %+v, want %+v", got, want)
	}

	if err := s.DeleteGroupMapPermission(context.Background(), mapID, groupID); err != nil {
		t.Fatalf("DeleteGroupMapPermission: %v", err)
	}

	if got := mustGetMapPermission(t, s, mapID, user); got != (domain.MapPermission{}) {
		t.Fatalf("after revoking group grant: got %+v, want none", got)
	}
}

func TestListMapsIncludesGroupGrants(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	owner := mustCreateUser(t, s, domain.Permissions{CanCreate: true})
	user := mustCreateUser(t, s, domain.Permissions{})
	bystander := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, owner)

	groupID, claim := mustCreateClaimGroup(t, s, domain.Permissions{})
	mustSyncGroups(t, s, user, claim)

	if mapListed(t, s, user, mapID) {
		t.Fatal("private map listed for a user with no grant")
	}

	mustSetGroupMapPermission(t, s, mapID, groupID, domain.MapPermission{CanView: true})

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

func TestGetMapPermissionAfterLeavingGroup(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)

	owner := mustCreateUser(t, s, domain.Permissions{CanCreate: true})
	user := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, owner)

	groupID, claim := mustCreateClaimGroup(t, s, domain.Permissions{})
	mustSetGroupMapPermission(t, s, mapID, groupID, domain.MapPermission{CanDelete: true})
	mustSyncGroups(t, s, user, claim)

	if got := mustGetMapPermission(t, s, mapID, user); !got.CanDelete {
		t.Fatalf("as member: got %+v, want CanDelete", got)
	}

	mustSyncGroups(t, s, user)

	if got := mustGetMapPermission(t, s, mapID, user); got != (domain.MapPermission{}) {
		t.Fatalf("after leaving the group: got %+v, want none", got)
	}
}
