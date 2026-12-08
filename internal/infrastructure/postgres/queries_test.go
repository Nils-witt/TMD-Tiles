package postgres

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// The tests in this file run each hand-written query at least once against
// Postgres, so a column list that drifts from its struct or a mistyped
// placeholder fails here rather than in a handler.

func TestMapContentQueries(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newTestStore(t)
	owner := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, owner)

	enabled := true

	updated, err := s.UpdateMap(ctx, mapID, domain.MapUpdate{Name: "content", Description: "d", AddressSyncEnabled: &enabled, UpdatedBy: owner})
	if err != nil {
		t.Fatalf("UpdateMap: %v", err)
	}

	if updated.Name != "content" || !updated.AddressSyncEnabled || updated.Owner != owner {
		t.Fatalf("UpdateMap = %+v", updated)
	}

	// A nil AddressSyncEnabled keeps the flag.
	if updated, err = s.UpdateMap(ctx, mapID, domain.MapUpdate{Name: "content", UpdatedBy: owner}); err != nil || !updated.AddressSyncEnabled {
		t.Fatalf("UpdateMap without flag = %+v, %v", updated, err)
	}

	bounds := &domain.MapVersionBounds{MinZoom: 1, MaxZoom: 3, West: 1, South: 2, East: 3, North: 4}

	m, err := s.IncrementMapVersion(ctx, mapID, owner, bounds)
	if err != nil {
		t.Fatalf("IncrementMapVersion: %v", err)
	}

	version := m.CurrentVersion

	versions, err := s.ListMapVersions(ctx, mapID)
	if err != nil || len(versions) != 1 || versions[0].Bounds == nil || *versions[0].Bounds != *bounds {
		t.Fatalf("ListMapVersions = %+v, %v", versions, err)
	}

	color := "#112233"
	if _, err := s.SetGeoObjectGroup(ctx, mapID, version, "group", &color, owner); err != nil {
		t.Fatalf("SetGeoObjectGroup: %v", err)
	}

	obj, err := s.CreateGeoObject(ctx, mapID, version, domain.GeoObjectInput{
		Name: "obj", Latitude: 50.5, Longitude: 7.25, Groups: []string{"group", "group"}, Actor: owner,
	})
	if err != nil {
		t.Fatalf("CreateGeoObject: %v", err)
	}

	if _, err := s.CreateGeoObject(ctx, mapID, version, domain.GeoObjectInput{Name: "bad", Groups: []string{"missing"}, Actor: owner}); !errors.Is(err, domain.ErrGeoObjectGroupInvalid) {
		t.Fatalf("CreateGeoObject with unknown group = %v, want ErrGeoObjectGroupInvalid", err)
	}

	minLat, maxLat, minLon, maxLon := 50.0, 51.0, 7.0, 8.0

	objects, err := s.ListGeoObjects(ctx, mapID, version, domain.GeoObjectFilter{Name: "OB", MinLat: &minLat, MaxLat: &maxLat, MinLon: &minLon, MaxLon: &maxLon})
	if err != nil || len(objects) != 1 || objects[0].Latitude != 50.5 || !slices.Equal(objects[0].Groups, []string{"group"}) {
		t.Fatalf("ListGeoObjects = %+v, %v", objects, err)
	}

	if _, err := s.UpdateGeoObject(ctx, mapID, version, obj.UUID, domain.GeoObjectInput{Name: "moved", Actor: owner}); err != nil {
		t.Fatalf("UpdateGeoObject: %v", err)
	}

	if got, err := s.GetGeoObject(ctx, obj.UUID); err != nil || got.Name != "moved" || len(got.Groups) != 0 {
		t.Fatalf("GetGeoObject = %+v, %v", got, err)
	}

	if _, err := s.SetMapLayer(ctx, mapID, version, "layer", []byte(`{"type":"FeatureCollection"}`), nil, owner); err != nil {
		t.Fatalf("SetMapLayer: %v", err)
	}

	layer, err := s.GetMapLayer(ctx, mapID, version, "layer")
	if err != nil || !json.Valid(layer.Data) {
		t.Fatalf("GetMapLayer = %+v, %v", layer, err)
	}

	if _, err := s.SetMapVersionAlias(ctx, mapID, "stable", version, owner); err != nil {
		t.Fatalf("SetMapVersionAlias: %v", err)
	}

	if got, err := s.GetMapVersionAlias(ctx, mapID, "stable"); err != nil || got != version {
		t.Fatalf("GetMapVersionAlias = %q, %v", got, err)
	}

	grantee := mustCreateUser(t, s, domain.Permissions{})
	if _, err := s.SetMapPermission(ctx, mapID, grantee, domain.MapPermission{CanView: true}, owner); err != nil {
		t.Fatalf("SetMapPermission: %v", err)
	}

	testCopyMap(t, s, mapID, version, owner)

	if err := s.DeleteMapVersion(ctx, mapID, version); !errors.Is(err, domain.ErrMapVersionCurrent) {
		t.Fatalf("DeleteMapVersion of the current version = %v, want ErrMapVersionCurrent", err)
	}

	if err := s.DeleteMap(ctx, mapID); err != nil {
		t.Fatalf("DeleteMap: %v", err)
	}
}

func testCopyMap(t *testing.T, s *Store, mapID uuid.UUID, version, owner string) {
	t.Helper()

	ctx := t.Context()

	copied, err := s.CopyMap(ctx, domain.MapCopy{
		SourceID: mapID, NewID: uuid.Must(uuid.NewV7()), Name: "copy", Versions: []string{version}, Permissions: true, Actor: owner,
	})
	if err != nil {
		t.Fatalf("CopyMap: %v", err)
	}

	if copied.CurrentVersion != version || copied.Owner != owner {
		t.Fatalf("CopyMap = %+v", copied)
	}

	objects, err := s.ListGeoObjects(ctx, copied.UUID, version, domain.GeoObjectFilter{})
	if err != nil || len(objects) != 1 {
		t.Fatalf("copied geo objects = %+v, %v", objects, err)
	}

	perms, err := s.ListMapPermissions(ctx, copied.UUID)
	if err != nil || len(perms) != 1 {
		t.Fatalf("copied permissions = %+v, %v", perms, err)
	}

	if _, err := s.CopyMap(ctx, domain.MapCopy{
		SourceID: mapID, NewID: uuid.Must(uuid.NewV7()), Name: "stale", Versions: []string{"999"}, Actor: owner,
	}); !errors.Is(err, domain.ErrMapCopyStale) {
		t.Fatalf("CopyMap of a missing version = %v, want ErrMapCopyStale", err)
	}
}

func TestSyncRemoteQueries(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newTestStore(t)
	owner := mustCreateUser(t, s, domain.Permissions{})

	remote, err := s.CreateSyncRemote(ctx, domain.SyncRemoteInput{Name: "r", BaseURL: "https://r.example.com", PollIntervalSec: 60, Actor: owner})
	if err != nil {
		t.Fatalf("CreateSyncRemote: %v", err)
	}

	if remote, err = s.UpdateSyncRemote(ctx, remote.ID, domain.SyncRemoteInput{Name: "r2", BaseURL: "https://r.example.com", PollIntervalSec: 30, Actor: owner}); err != nil || remote.Name != "r2" {
		t.Fatalf("UpdateSyncRemote = %+v, %v", remote, err)
	}

	mapID := mustCreateMap(t, s, owner)
	if err := s.SetSyncRemoteSelectedMaps(ctx, remote.ID, []uuid.UUID{mapID}); err != nil {
		t.Fatalf("SetSyncRemoteSelectedMaps: %v", err)
	}

	if ids, err := s.ListSyncRemoteSelectedMaps(ctx, remote.ID); err != nil || !slices.Equal(ids, []uuid.UUID{mapID}) {
		t.Fatalf("ListSyncRemoteSelectedMaps = %v, %v", ids, err)
	}

	synced, err := s.UpsertSyncedMap(ctx, domain.SyncedMap{ID: uuid.Must(uuid.NewV7()), Name: "mirror", SyncRemoteID: remote.ID, Actor: owner})
	if err != nil || synced.SyncRemoteName != "r2" || synced.Owner != owner {
		t.Fatalf("UpsertSyncedMap = %+v, %v", synced, err)
	}

	if ids, err := s.ListSyncedMapIDs(ctx, remote.ID); err != nil || !slices.Equal(ids, []uuid.UUID{synced.UUID}) {
		t.Fatalf("ListSyncedMapIDs = %v, %v", ids, err)
	}

	if err := s.DeleteSyncRemote(ctx, remote.ID); err != nil {
		t.Fatalf("DeleteSyncRemote: %v", err)
	}

	if _, err := s.GetSyncRemote(ctx, remote.ID); !errors.Is(err, domain.ErrSyncRemoteNotFound) {
		t.Fatalf("GetSyncRemote after delete = %v, want ErrSyncRemoteNotFound", err)
	}
}

func TestAPIKeyScopeQueries(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newTestStore(t)
	owner := mustCreateUser(t, s, domain.Permissions{})
	mapID := mustCreateMap(t, s, owner)

	key, err := s.CreateAPIKey(ctx, owner, "key", owner, testRSAPublicKeyPEM(t, 2048), uuid.Must(uuid.NewV7()))
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}

	if _, err := s.SetAPIKeyScope(ctx, owner, key.ID, mapID, []string{"1", "2"}); err != nil {
		t.Fatalf("SetAPIKeyScope: %v", err)
	}

	scopes, err := s.ListAPIKeyScopes(ctx, owner, key.ID)
	if err != nil || len(scopes) != 1 || !slices.Equal(scopes[0].Versions, []string{"1", "2"}) {
		t.Fatalf("ListAPIKeyScopes = %+v, %v", scopes, err)
	}

	if ok, err := s.APIKeyCanAccessMapVersion(ctx, key.ID, mapID, "3"); err != nil || ok {
		t.Fatalf("APIKeyCanAccessMapVersion(3) = %v, %v; want false", ok, err)
	}

	if ok, err := s.APIKeyCanAccessMapVersion(ctx, key.ID, mapID, "2"); err != nil || !ok {
		t.Fatalf("APIKeyCanAccessMapVersion(2) = %v, %v; want true", ok, err)
	}
}
