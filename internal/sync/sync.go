package sync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/mapdata"
	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
)

// maxConcurrentMapSyncs is small since each map sync can download a large
// archive.
const maxConcurrentMapSyncs = 4

// versionsToPull returns the missing versions oldest first, so an interrupted
// sync resumes cleanly.
func versionsToPull(alreadyLocal map[string]bool, remote []store.MapVersionRecord) []store.MapVersionRecord {
	var toPull []store.MapVersionRecord

	for _, v := range remote {
		if !alreadyLocal[v.Version] {
			toPull = append(toPull, v)
		}
	}

	sort.Slice(toPull, func(i, j int) bool {
		return toPull[i].CreatedAt.Before(toPull[j].CreatedAt)
	})

	return toPull
}

// reconcileAliases returns aliases to create or repoint and names to delete.
func reconcileAliases(local, remote []store.MapVersionAlias) (toSet []store.MapVersionAlias, toDelete []string) {
	localByAlias := make(map[string]store.MapVersionAlias, len(local))
	for _, a := range local {
		localByAlias[a.Alias] = a
	}

	remoteByAlias := make(map[string]store.MapVersionAlias, len(remote))
	for _, a := range remote {
		remoteByAlias[a.Alias] = a
	}

	for _, r := range remote {
		if l, ok := localByAlias[r.Alias]; !ok || l.Version != r.Version {
			toSet = append(toSet, r)
		}
	}

	for _, l := range local {
		if _, ok := remoteByAlias[l.Alias]; !ok {
			toDelete = append(toDelete, l.Alias)
		}
	}

	return toSet, toDelete
}

// mapsToSync keeps the maps that are selected, or, with syncNewMaps, not yet
// known locally, so a new remote map is picked up the first time it's seen
// while a known but unselected one stays out. Callers skip it when SyncAllMaps
// is set.
func mapsToSync(maps []store.MapRecord, syncNewMaps bool, selected, knownLocally map[uuid.UUID]bool) []store.MapRecord {
	var toSync []store.MapRecord

	for _, m := range maps {
		if selected[m.UUID] || (syncNewMaps && !knownLocally[m.UUID]) {
			toSync = append(toSync, m)
		}
	}

	return toSync
}

// vanishedMaps returns the mirrored maps remote no longer lists. remote must be
// the complete list, not the selection: a deselected map is still on the remote
// and stays mirrored.
func vanishedMaps(mirrored []uuid.UUID, remote []store.MapRecord) []uuid.UUID {
	onRemote := make(map[uuid.UUID]bool, len(remote))
	for _, m := range remote {
		onRemote[m.UUID] = true
	}

	var gone []uuid.UUID

	for _, id := range mirrored {
		if !onRemote[id] {
			gone = append(gone, id)
		}
	}

	return gone
}

// reconcileGeoObjects returns objects to upsert (new, or UpdatedAt differs, so
// unchanged ones aren't rewritten every tick) and ids to delete.
func reconcileGeoObjects(local, remote []store.GeoObjectRecord) (toUpsert []store.GeoObjectRecord, toDelete []uuid.UUID) {
	localByID := make(map[uuid.UUID]store.GeoObjectRecord, len(local))
	for _, l := range local {
		localByID[l.UUID] = l
	}

	remoteByID := make(map[uuid.UUID]bool, len(remote))
	for _, r := range remote {
		remoteByID[r.UUID] = true
		if l, ok := localByID[r.UUID]; !ok || !l.UpdatedAt.Equal(r.UpdatedAt) {
			toUpsert = append(toUpsert, r)
		}
	}

	for _, l := range local {
		if !remoteByID[l.UUID] {
			toDelete = append(toDelete, l.UUID)
		}
	}

	return toUpsert, toDelete
}

func selectedMapSet(ctx context.Context, st *store.Store, remoteID uuid.UUID) (map[uuid.UUID]bool, error) {
	ids, err := st.ListSyncRemoteSelectedMaps(ctx, remoteID)
	if err != nil {
		return nil, fmt.Errorf("list selected maps: %w", err)
	}

	set := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}

	return set, nil
}

func knownLocallyMapSet(ctx context.Context, st *store.Store, maps []store.MapRecord) (map[uuid.UUID]bool, error) {
	known := make(map[uuid.UUID]bool, len(maps))

	for _, m := range maps {
		_, err := st.GetMap(ctx, m.UUID)
		switch {
		case err == nil:
			known[m.UUID] = true
		case errors.Is(err, store.ErrMapNotFound):
		default:
			return nil, fmt.Errorf("check local map %s: %w", m.UUID, err)
		}
	}

	return known, nil
}

// mapsForRemote also returns the remote's complete map list, for
// removeVanishedMaps.
func mapsForRemote(ctx context.Context, st *store.Store, client *Client, remote store.SyncRemote, logs *LogStore) (toSync, all []store.MapRecord, err error) {
	all, err = client.ListMaps(ctx)
	if err != nil {
		logs.errf(remote.ID, "sync remote %s (%s): list remote maps: %v", remote.Name, remote.ID, err)
		return nil, nil, fmt.Errorf("list remote maps: %w", err)
	}

	if remote.SyncAllMaps {
		return all, all, nil
	}

	selected, err := selectedMapSet(ctx, st, remote.ID)
	if err != nil {
		logs.errf(remote.ID, "sync remote %s (%s): %v", remote.Name, remote.ID, err)
		return nil, nil, err
	}

	known, err := knownLocallyMapSet(ctx, st, all)
	if err != nil {
		logs.errf(remote.ID, "sync remote %s (%s): %v", remote.Name, remote.ID, err)
		return nil, nil, err
	}

	return mapsToSync(all, remote.SyncNewMaps, selected, known), all, nil
}

// removeVanishedMaps is the only way a synced map goes away. remoteMaps must
// come from a successful listing, so a failed request can't be mistaken for
// every map being gone.
func removeVanishedMaps(ctx context.Context, st *store.Store, dataRoot string, remote store.SyncRemote, remoteMaps []store.MapRecord, logs *LogStore) error {
	mirrored, err := st.ListSyncedMapIDs(ctx, remote.ID)
	if err != nil {
		logs.errf(remote.ID, "sync remote %s (%s): %v", remote.Name, remote.ID, err)
		return err
	}

	for _, id := range vanishedMaps(mirrored, remoteMaps) {
		logs.logf(remote.ID, "sync remote %s (%s): map %s is gone from the remote, deleting it locally", remote.Name, remote.ID, id)

		err := mapdata.Delete(ctx, st, dataRoot, id)

		switch {
		case errors.Is(err, mapdata.ErrFilesLeft):
			// The row is already gone; leftover files only waste disk.
			logs.errf(remote.ID, "sync remote %s (%s): remove files of map %s: %v", remote.Name, remote.ID, id, err)
		case err != nil && !errors.Is(err, store.ErrMapNotFound):
			err = fmt.Errorf("delete vanished map %s: %w", id, err)
			logs.errf(remote.ID, "sync remote %s (%s): %v", remote.Name, remote.ID, err)

			return err
		}

		st.PublishEvent(events.Event{Type: events.TypeChange, Entity: events.EntityMap, Action: events.ActionDelete, ID: id.String(), MapID: id.String()})
	}

	return nil
}

// syncRemoteOnce mirrors every selected map, bounded by maxConcurrentMapSyncs,
// and deletes the mirrored maps the remote no longer lists.
func syncRemoteOnce(ctx context.Context, st *store.Store, dataRoot string, perms tilearchive.ArchivePerms, client *Client, remote store.SyncRemote, logs *LogStore) error {
	maps, remoteMaps, err := mapsForRemote(ctx, st, client, remote, logs)
	if err != nil {
		return err
	}

	if err := removeVanishedMaps(ctx, st, dataRoot, remote, remoteMaps, logs); err != nil {
		return err
	}

	logs.logf(remote.ID, "sync remote %s (%s): syncing %d remote map(s)", remote.Name, remote.ID, len(maps))

	// Manager.reconcile made sure this account exists.
	actor := store.SyncUsername

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrentMapSyncs)

	for _, rm := range maps {
		g.Go(func() error {
			if err := syncMap(gctx, st, dataRoot, perms, client, remote, rm, actor, logs); err != nil {
				err = fmt.Errorf("sync map %s: %w", rm.UUID, err)
				// errgroup.Wait only returns the first error, so log each one
				// here.
				logs.errf(remote.ID, "sync remote %s (%s): %v", remote.Name, remote.ID, err)

				return err
			}

			return nil
		})
	}

	return g.Wait()
}

// syncMap pulls missing versions before reconciling aliases and
// current_version, which reference them. If the remote races ahead of what's
// pulled, a later tick catches up.
func syncMap(ctx context.Context, st *store.Store, dataRoot string, perms tilearchive.ArchivePerms, client *Client, remote store.SyncRemote, rm store.MapRecord, actor string, logs *LogStore) error {
	change := beginMapChange(ctx, st, rm.UUID)

	// A pass that fails part-way still announces what it applied.
	defer change.publish(ctx)

	if _, err := st.UpsertSyncedMap(ctx, store.SyncedMap{
		ID:               rm.UUID,
		Name:             rm.Name,
		Description:      rm.Description,
		VisibleToAll:     rm.VisibleToAll,
		AnonymousAllowed: rm.AnonymousAllowed,
		SyncRemoteID:     remote.ID,
		Actor:            actor,
	}); err != nil {
		logs.errf(remote.ID, "sync map %s (%s): upsert local map: %v", rm.Name, rm.UUID, err)
		return fmt.Errorf("upsert local map: %w", err)
	}

	remoteVersions, err := client.ListVersions(ctx, rm.UUID)
	if err != nil {
		logs.errf(remote.ID, "sync map %s (%s): list remote versions: %v", rm.Name, rm.UUID, err)
		return fmt.Errorf("list remote versions: %w", err)
	}

	alreadyLocal, err := localVersionSet(ctx, st, rm.UUID, remoteVersions)
	if err != nil {
		logs.errf(remote.ID, "sync map %s (%s): %v", rm.Name, rm.UUID, err)
		return err
	}

	toPull := versionsToPull(alreadyLocal, remoteVersions)
	if len(toPull) > 0 {
		logs.logf(remote.ID, "sync map %s (%s): pulling %d new version(s)", rm.Name, rm.UUID, len(toPull))
	}

	for _, v := range toPull {
		if err := pullVersion(ctx, st, dataRoot, perms, client, rm.UUID, v, remote.ID, logs); err != nil {
			err = fmt.Errorf("pull version %s: %w", v.Version, err)
			logs.errf(remote.ID, "sync map %s (%s): %v", rm.Name, rm.UUID, err)

			return err
		}

		change.pulled = true
	}

	if err := reconcileMapAliases(ctx, st, client, rm.UUID, actor, remote.ID, logs); err != nil {
		err = fmt.Errorf("reconcile aliases: %w", err)
		logs.errf(remote.ID, "sync map %s (%s): %v", rm.Name, rm.UUID, err)

		return err
	}

	if err := syncMapGeoData(ctx, st, client, remote, rm, remoteVersions, logs); err != nil {
		return err
	}

	if rm.CurrentVersion == "" {
		return nil
	}

	if err := st.SetSyncedCurrentVersion(ctx, rm.UUID, rm.CurrentVersion); err != nil && !errors.Is(err, store.ErrSyncedVersionNotRecorded) {
		err = fmt.Errorf("set current version: %w", err)
		logs.errf(remote.ID, "sync map %s (%s): %v", rm.Name, rm.UUID, err)

		return err
	}

	return nil
}

// syncMapGeoData is split out of syncMap for gocyclo. Groups sync before the
// geo objects whose memberships reference them.
func syncMapGeoData(ctx context.Context, st *store.Store, client *Client, remote store.SyncRemote, rm store.MapRecord, remoteVersions []store.MapVersionRecord, logs *LogStore) error {
	if err := syncMapGeoObjectGroups(ctx, st, client, remote, rm, remoteVersions, logs); err != nil {
		return err
	}

	if err := syncMapGeoObjects(ctx, st, client, remote, rm, remoteVersions, logs); err != nil {
		return err
	}

	return syncMapLayers(ctx, st, client, remote, rm, remoteVersions, logs)
}

func localVersionSet(ctx context.Context, st *store.Store, mapID uuid.UUID, remoteVersions []store.MapVersionRecord) (map[string]bool, error) {
	alreadyLocal := make(map[string]bool, len(remoteVersions))

	for _, v := range remoteVersions {
		has, err := st.HasMapVersion(ctx, mapID, v.Version)
		if err != nil {
			return nil, fmt.Errorf("check local version %s: %w", v.Version, err)
		}

		alreadyLocal[v.Version] = has
	}

	return alreadyLocal, nil
}

// reconcileMapAliases skips an alias whose target isn't pulled yet; a later
// tick picks it up.
func reconcileMapAliases(ctx context.Context, st *store.Store, client *Client, mapID uuid.UUID, actor string, remoteID uuid.UUID, logs *LogStore) error {
	remoteAliases, err := client.ListAliases(ctx, mapID)
	if err != nil {
		logs.errf(remoteID, "sync map %s: list remote aliases: %v", mapID, err)
		return fmt.Errorf("list remote aliases: %w", err)
	}

	localAliases, err := st.ListMapVersionAliases(ctx, mapID)
	if err != nil {
		logs.errf(remoteID, "sync map %s: list local aliases: %v", mapID, err)
		return fmt.Errorf("list local aliases: %w", err)
	}

	toSet, toDelete := reconcileAliases(localAliases, remoteAliases)
	if len(toSet) > 0 || len(toDelete) > 0 {
		logs.logf(remoteID, "sync map %s: setting %d alias(es), deleting %d alias(es)", mapID, len(toSet), len(toDelete))
	}

	// Announce whatever was applied, even if a later alias fails.
	changed := false

	defer func() {
		if changed {
			publishSynced(st, events.EntityMapAlias, mapID, "")
		}
	}()

	for _, a := range toSet {
		has, err := st.HasMapVersion(ctx, mapID, a.Version)
		if err != nil {
			logs.errf(remoteID, "sync map %s: check alias target version %s: %v", mapID, a.Version, err)
			return fmt.Errorf("check alias target version %s: %w", a.Version, err)
		}

		if !has {
			continue
		}

		if _, err := st.SetMapVersionAlias(ctx, mapID, a.Alias, a.Version, actor); err != nil {
			logs.errf(remoteID, "sync map %s: set alias %s: %v", mapID, a.Alias, err)
			return fmt.Errorf("set alias %s: %w", a.Alias, err)
		}

		changed = true
	}

	for _, alias := range toDelete {
		if err := st.DeleteMapVersionAlias(ctx, mapID, alias); err != nil {
			logs.errf(remoteID, "sync map %s: delete alias %s: %v", mapID, alias, err)
			return fmt.Errorf("delete alias %s: %w", alias, err)
		}

		changed = true
	}

	return nil
}

func syncMapGeoObjects(ctx context.Context, st *store.Store, client *Client, remote store.SyncRemote, rm store.MapRecord, remoteVersions []store.MapVersionRecord, logs *LogStore) error {
	if !remote.SyncGeoObjects {
		return nil
	}

	for _, v := range remoteVersions {
		if err := syncGeoObjectsForVersion(ctx, st, client, rm.UUID, v.Version, remote.ID, logs); err != nil {
			err = fmt.Errorf("sync geo objects for version %s: %w", v.Version, err)
			logs.errf(remote.ID, "sync map %s (%s): %v", rm.Name, rm.UUID, err)

			return err
		}
	}

	return nil
}

func syncGeoObjectsForVersion(ctx context.Context, st *store.Store, client *Client, mapID uuid.UUID, version string, remoteID uuid.UUID, logs *LogStore) error {
	remoteObjs, err := client.ListGeoObjects(ctx, mapID, version)
	if err != nil {
		logs.errf(remoteID, "sync map %s: list remote geo objects for version %s: %v", mapID, version, err)
		return fmt.Errorf("list remote geo objects: %w", err)
	}

	localObjs, err := st.ListGeoObjects(ctx, mapID, version, store.GeoObjectFilter{})
	if err != nil {
		logs.errf(remoteID, "sync map %s: list local geo objects for version %s: %v", mapID, version, err)
		return fmt.Errorf("list local geo objects: %w", err)
	}

	toUpsert, toDelete := reconcileGeoObjects(localObjs, remoteObjs)
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		logs.logf(remoteID, "sync map %s: upserting %d geo object(s), deleting %d geo object(s) for version %s", mapID, len(toUpsert), len(toDelete), version)
	}

	// One notice per version, even if a later object fails: a sync can touch
	// thousands.
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		defer publishSynced(st, events.EntityGeoObject, mapID, version)
	}

	for _, g := range toUpsert {
		if _, err := st.UpsertSyncedGeoObject(ctx, g); err != nil {
			logs.errf(remoteID, "sync map %s: upsert geo object %s: %v", mapID, g.UUID, err)
			return fmt.Errorf("upsert geo object %s: %w", g.UUID, err)
		}
	}

	for _, id := range toDelete {
		if err := st.DeleteGeoObject(ctx, mapID, version, id); err != nil && !errors.Is(err, store.ErrGeoObjectNotFound) {
			logs.errf(remoteID, "sync map %s: delete geo object %s: %v", mapID, id, err)
			return fmt.Errorf("delete geo object %s: %w", id, err)
		}
	}

	return nil
}

// pullVersion treats map_versions as the only record of a finished version:
//
//  1. Skip if already recorded.
//  2. Download the archive to a temp file.
//  3. Extract it into a staging directory.
//  4. Rebuild the tile index and compute bounds locally rather than trusting
//     the remote.
//  5. Remove an orphaned directory left by a crash between 6 and 7.
//  6. Rename the staging directory into place and build its archive.
//  7. Record the version.
//
// A crash between 6 and 7 only means the next tick redoes the work.
func pullVersion(ctx context.Context, st *store.Store, dataRoot string, perms tilearchive.ArchivePerms, client *Client, mapID uuid.UUID, v store.MapVersionRecord, remoteID uuid.UUID, logs *LogStore) error {
	has, err := st.HasMapVersion(ctx, mapID, v.Version)
	if err != nil {
		logs.errf(remoteID, "sync map %s: check existing version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("check existing version: %w", err)
	}

	if has {
		return nil
	}

	logs.logf(remoteID, "sync map %s: downloading version %s", mapID, v.Version)

	tmpPath, err := client.DownloadArchive(ctx, mapID, v.Version)
	if err != nil {
		logs.errf(remoteID, "sync map %s: download archive for version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("download archive: %w", err)
	}
	defer func() { _ = os.Remove(tmpPath) }()

	dir := tilearchive.MapDir(dataRoot, mapID)

	stagingDir, err := tilearchive.ExtractArchive(tmpPath, dir)
	if err != nil {
		logs.errf(remoteID, "sync map %s: extract archive for version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("extract archive: %w", err)
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if err := tilearchive.WriteTileIndex(stagingDir); err != nil {
		logs.errf(remoteID, "sync map %s: write tile index for version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("write tile index: %w", err)
	}

	bounds, err := tilearchive.ComputeBounds(stagingDir)
	if err != nil && !errors.Is(err, tilearchive.ErrNoTiles) {
		logs.errf(remoteID, "sync map %s: compute bounds for version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("compute bounds: %w", err)
	}

	destDir := filepath.Join(dir, v.Version)

	if err := os.RemoveAll(destDir); err != nil {
		logs.errf(remoteID, "sync map %s: clear orphaned dir for version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("clear orphaned version dir: %w", err)
	}

	if err := os.Rename(stagingDir, destDir); err != nil {
		logs.errf(remoteID, "sync map %s: store version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("store version: %w", err)
	}

	// Built from the local tiles, like the index, and before step 7, so a
	// failure is retried next tick.
	if err := tilearchive.EnsureArchivesDir(dataRoot, perms.Dir); err != nil {
		logs.errf(remoteID, "sync map %s: prepare archive for version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("prepare version archive: %w", err)
	}

	if err := tilearchive.WriteVersionArchive(destDir, tilearchive.MapVersionArchivePath(dataRoot, mapID, v.Version), perms.File); err != nil {
		logs.errf(remoteID, "sync map %s: build archive for version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("build version archive: %w", err)
	}

	if err := st.RecordSyncedMapVersion(ctx, mapID, v.Version, v.CreatedBy, v.CreatedAt, (*store.MapVersionBounds)(bounds)); err != nil {
		logs.errf(remoteID, "sync map %s: record version %s: %v", mapID, v.Version, err)
		return fmt.Errorf("record version: %w", err)
	}

	logs.logf(remoteID, "sync map %s: version %s pulled successfully", mapID, v.Version)

	return nil
}
