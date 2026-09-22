package sync

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/store"
)

// syncMapLayers reconciles rm's GeoJSON layers for every one of
// remoteVersions. Unlike geo objects it isn't behind a remote setting: layers
// are always mirrored. A remote that predates layers (404 on the list call)
// is skipped without error, since it has none.
func syncMapLayers(ctx context.Context, st *store.Store, client *Client, remote store.SyncRemote, rm store.MapRecord, remoteVersions []store.MapVersionRecord, logs *LogStore) error {
	for _, v := range remoteVersions {
		err := syncLayersForVersion(ctx, st, client, rm.UUID, v.Version, remote.ID, logs)
		if isNotFound(err) {
			return nil
		}

		if err != nil {
			err = fmt.Errorf("sync layers for version %s: %w", v.Version, err)
			logs.errf(remote.ID, "sync map %s (%s): %v", rm.Name, rm.UUID, err)

			return err
		}
	}

	return nil
}

// isNotFound reports whether err is the remote answering 404.
func isNotFound(err error) bool {
	statusErr, ok := errors.AsType[*StatusError](err)

	return ok && statusErr.Status == http.StatusNotFound
}

// syncLayersForVersion reconciles mapID's layers for version against the
// remote, via reconcileLayers. The remote's data is fetched only for layers
// that are new or changed.
func syncLayersForVersion(ctx context.Context, st *store.Store, client *Client, mapID uuid.UUID, version string, remoteID uuid.UUID, logs *LogStore) error {
	remoteLayers, err := client.ListMapLayers(ctx, mapID, version)
	if err != nil {
		if !isNotFound(err) {
			logs.errf(remoteID, "sync map %s: list remote layers for version %s: %v", mapID, version, err)
		}

		return fmt.Errorf("list remote layers: %w", err)
	}

	localLayers, err := st.ListMapLayers(ctx, mapID, version)
	if err != nil {
		logs.errf(remoteID, "sync map %s: list local layers for version %s: %v", mapID, version, err)
		return fmt.Errorf("list local layers: %w", err)
	}

	toUpsert, toDelete := reconcileLayers(localLayers, remoteLayers)
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		logs.logf(remoteID, "sync map %s: upserting %d layer(s), deleting %d layer(s) for version %s", mapID, len(toUpsert), len(toDelete), version)
	}

	// One notice per version, not per layer, and even if a later layer fails.
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		defer publishSynced(st, events.EntityMapVersionLayer, mapID, version)
	}

	for _, info := range toUpsert {
		if err := pullLayer(ctx, st, client, mapID, version, info, remoteID, logs); err != nil {
			return err
		}
	}

	for _, name := range toDelete {
		if err := st.DeleteMapLayer(ctx, mapID, version, name); err != nil && !errors.Is(err, store.ErrMapLayerNotFound) {
			logs.errf(remoteID, "sync map %s: delete layer %q: %v", mapID, name, err)
			return fmt.Errorf("delete layer %q: %w", name, err)
		}
	}

	return nil
}

// pullLayer downloads one layer's document and stores it under the remote's
// metadata. A layer that vanished on the remote since it was listed is
// skipped; the next sync sees it gone.
func pullLayer(ctx context.Context, st *store.Store, client *Client, mapID uuid.UUID, version string, info store.MapLayerInfo, remoteID uuid.UUID, logs *LogStore) error {
	data, err := client.GetMapLayer(ctx, mapID, version, info.Name)
	if isNotFound(err) {
		return nil
	}

	if err != nil {
		logs.errf(remoteID, "sync map %s: fetch layer %q for version %s: %v", mapID, info.Name, version, err)
		return fmt.Errorf("fetch layer %q: %w", info.Name, err)
	}

	if err := st.UpsertSyncedMapLayer(ctx, mapID, version, store.MapLayerRecord{MapLayerInfo: info, Data: data}); err != nil {
		logs.errf(remoteID, "sync map %s: upsert layer %q for version %s: %v", mapID, info.Name, version, err)
		return fmt.Errorf("upsert layer %q: %w", info.Name, err)
	}

	return nil
}

// reconcileLayers compares local against remote layer state for one map
// version and reports what's needed to make local match: layers to create or
// overwrite (toUpsert — new, or whose UpdatedAt differs from the local copy)
// and names to delete (present locally, absent remotely). Remote layers whose
// name isn't a valid layer name are ignored. Pure and DB-free so it's
// directly unit-testable.
//
//nolint:dupl // structurally the same as reconcileGeoObjectGroups; see that function's nolint for why
func reconcileLayers(local, remote []store.MapLayerInfo) (toUpsert []store.MapLayerInfo, toDelete []string) {
	localByName := make(map[string]store.MapLayerInfo, len(local))
	for _, l := range local {
		localByName[l.Name] = l
	}

	remoteNames := make(map[string]bool, len(remote))

	for _, r := range remote {
		if !store.ValidLayerName(r.Name) {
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
