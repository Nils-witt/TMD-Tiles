package postgres

import (
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestDeleteMapLeavesNothingForAMapSyncedBackUnderTheSameID(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := mustCreateUser(t, s, domain.Permissions{CanCreate: true})
	user := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, owner)

	if _, err := s.SetMapPermission(t.Context(), mapID, user, domain.MapPermission{CanView: true}, owner); err != nil {
		t.Fatalf("SetMapPermission: %v", err)
	}

	// Warms the cache that the deletion must not leave behind.
	if got := mustGetMapPermission(t, s, mapID, user); !got.CanView {
		t.Fatalf("before deletion: got %+v, want CanView", got)
	}

	if err := s.DeleteMap(t.Context(), mapID); err != nil {
		t.Fatalf("DeleteMap: %v", err)
	}

	// What sync does when the map comes back from a remote.
	mustExec(t, s, `
		INSERT INTO maps (uuid, name, created_by, updated_by, owner_id)
		SELECT $1, $2, $3, $3, id FROM users WHERE username = $3
	`, mapID, uniqueName("map"), owner)

	if got := mustGetMapPermission(t, s, mapID, user); got != (domain.MapPermission{}) {
		t.Errorf("map that came back kept the old grant: got %+v", got)
	}
}
