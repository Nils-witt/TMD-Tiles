package sync

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/store"
)

// syncMapGeoObjectGroups only runs with SyncGeoObjects, since groups only
// matter with their geo objects. It must run before syncMapGeoObjects, whose
// memberships reference the groups by name.
func syncMapGeoObjectGroups(ctx context.Context, st *store.Store, client *Client, remote store.SyncRemote, rm store.MapRecord, remoteVersions []store.MapVersionRecord, logs *LogStore) error {
	if !remote.SyncGeoObjects {
		return nil
	}

	for _, v := range remoteVersions {
		err := syncGeoObjectGroupsForVersion(ctx, st, client, rm.UUID, v.Version, remote.ID, logs)
		if isNotFound(err) {
			return nil
		}

		if err != nil {
			err = fmt.Errorf("sync geo object groups for version %s: %w", v.Version, err)
			logs.errf(remote.ID, "sync map %s (%s): %v", rm.Name, rm.UUID, err)

			return err
		}
	}

	return nil
}

func syncGeoObjectGroupsForVersion(ctx context.Context, st *store.Store, client *Client, mapID uuid.UUID, version string, remoteID uuid.UUID, logs *LogStore) error {
	remoteGroups, err := client.ListGeoObjectGroups(ctx, mapID, version)
	if err != nil {
		if !isNotFound(err) {
			logs.errf(remoteID, "sync map %s: list remote geo object groups for version %s: %v", mapID, version, err)
		}

		return fmt.Errorf("list remote geo object groups: %w", err)
	}

	localGroups, err := st.ListGeoObjectGroups(ctx, mapID, version)
	if err != nil {
		logs.errf(remoteID, "sync map %s: list local geo object groups for version %s: %v", mapID, version, err)
		return fmt.Errorf("list local geo object groups: %w", err)
	}

	toUpsert, toDelete := reconcileGeoObjectGroups(localGroups, remoteGroups)
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		logs.logf(remoteID, "sync map %s: upserting %d geo object group(s), deleting %d geo object group(s) for version %s", mapID, len(toUpsert), len(toDelete), version)
	}

	// One notice per version, even if a later group fails.
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		defer publishSynced(st, events.EntityGeoObjectGroup, mapID, version)
	}

	for _, info := range toUpsert {
		if err := st.UpsertSyncedGeoObjectGroup(ctx, mapID, version, info); err != nil {
			logs.errf(remoteID, "sync map %s: upsert geo object group %q: %v", mapID, info.Name, err)
			return fmt.Errorf("upsert geo object group %q: %w", info.Name, err)
		}
	}

	for _, name := range toDelete {
		if err := st.DeleteGeoObjectGroup(ctx, mapID, version, name); err != nil && !errors.Is(err, store.ErrGeoObjectGroupNotFound) {
			logs.errf(remoteID, "sync map %s: delete geo object group %q: %v", mapID, name, err)
			return fmt.Errorf("delete geo object group %q: %w", name, err)
		}
	}

	return nil
}

// reconcileGeoObjectGroups returns groups to upsert (new, or UpdatedAt differs)
// and names to delete, ignoring remote groups with invalid names.
//
//nolint:dupl // structurally the same as reconcileLayers; both reconcile a named, versioned, timestamped entity by the same rule, and a shared generic helper isn't worth the indirection here
func reconcileGeoObjectGroups(local, remote []store.GeoObjectGroupInfo) (toUpsert []store.GeoObjectGroupInfo, toDelete []string) {
	localByName := make(map[string]store.GeoObjectGroupInfo, len(local))
	for _, l := range local {
		localByName[l.Name] = l
	}

	remoteNames := make(map[string]bool, len(remote))

	for _, r := range remote {
		if !store.ValidGeoObjectGroupName(r.Name) {
			continue
		}

		remoteNames[r.Name] = true

		if l, ok := localByName[r.Name]; !ok || !l.UpdatedAt.Equal(r.UpdatedAt) {
			toUpsert = append(toUpsert, r)
		}
	}

	for _, l := range local {
		if !remoteNames[l.Name] {
			toDelete = append(toDelete, l.Name)
		}
	}

	return toUpsert, toDelete
}
