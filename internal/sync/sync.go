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

	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/mapdata"
	"nilswitt.dev/tmd-tiles/internal/tilearchive"
)

// maxConcurrentMapSyncs is small since each map sync can download a large
// archive.
const maxConcurrentMapSyncs = 4

// versionsToPull returns the missing versions oldest first, so an interrupted
// sync resumes cleanly.
func versionsToPull(alreadyLocal map[string]bool, remote []postgres.MapVersionRecord) []postgres.MapVersionRecord {
	var toPull []postgres.MapVersionRecord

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
func reconcileAliases(local, remote []postgres.MapVersionAlias) (toSet []postgres.MapVersionAlias, toDelete []string) {
	localByAlias := make(map[string]postgres.MapVersionAlias, len(local))
	for _, a := range local {
		localByAlias[a.Alias] = a
	}

	remoteByAlias := make(map[string]postgres.MapVersionAlias, len(remote))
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
func mapsToSync(maps []postgres.MapRecord, syncNewMaps bool, selected, knownLocally map[uuid.UUID]bool) []postgres.MapRecord {
	var toSync []postgres.MapRecord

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
func vanishedMaps(mirrored []uuid.UUID, remote []postgres.MapRecord) []uuid.UUID {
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
func reconcileGeoObjects(local, remote []postgres.GeoObjectRecord) (toUpsert []postgres.GeoObjectRecord, toDelete []uuid.UUID) {
	localByID := make(map[uuid.UUID]postgres.GeoObjectRecord, len(local))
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

// remoteSyncer runs one sync pass against one remote. Its methods return
// wrapped errors without logging them: syncOnce records each failed map once,
// and the worker records the pass outcome.
type remoteSyncer struct {
	st       *postgres.Store
	dataRoot string
	perms    tilearchive.ArchivePerms
	client   *Client
	remote   postgres.SyncRemote
	actor    string
	logs     *LogStore
}

// logf records an info entry for the remote.
func (s *remoteSyncer) logf(format string, args ...any) {
	s.logs.logf(s.remote.ID, format, args...)
}

// errf records an error entry for the remote.
func (s *remoteSyncer) errf(format string, args ...any) {
	s.logs.errf(s.remote.ID, format, args...)
}

// remoteLogf records an info entry prefixed with the remote's name and id.
func (s *remoteSyncer) remoteLogf(format string, args ...any) {
	s.logf("sync remote %s (%s): %s", s.remote.Name, s.remote.ID, fmt.Sprintf(format, args...))
}

func (s *remoteSyncer) selectedMapSet(ctx context.Context) (map[uuid.UUID]bool, error) {
	ids, err := s.st.ListSyncRemoteSelectedMaps(ctx, s.remote.ID)
	if err != nil {
		return nil, fmt.Errorf("list selected maps: %w", err)
	}

	set := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}

	return set, nil
}

func (s *remoteSyncer) knownLocallyMapSet(ctx context.Context, maps []postgres.MapRecord) (map[uuid.UUID]bool, error) {
	known := make(map[uuid.UUID]bool, len(maps))

	for _, m := range maps {
		_, err := s.st.GetMap(ctx, m.UUID)
		switch {
		case err == nil:
			known[m.UUID] = true
		case errors.Is(err, postgres.ErrMapNotFound):
		default:
			return nil, fmt.Errorf("check local map %s: %w", m.UUID, err)
		}
	}

	return known, nil
}

// mapsForRemote also returns the remote's complete map list, for
// removeVanishedMaps.
func (s *remoteSyncer) mapsForRemote(ctx context.Context) (toSync, all []postgres.MapRecord, err error) {
	all, err = s.client.ListMaps(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list remote maps: %w", err)
	}

	if s.remote.SyncAllMaps {
		return all, all, nil
	}

	selected, err := s.selectedMapSet(ctx)
	if err != nil {
		return nil, nil, err
	}

	known, err := s.knownLocallyMapSet(ctx, all)
	if err != nil {
		return nil, nil, err
	}

	return mapsToSync(all, s.remote.SyncNewMaps, selected, known), all, nil
}

// removeVanishedMaps is the only way a synced map goes away. remoteMaps must
// come from a successful listing, so a failed request can't be mistaken for
// every map being gone.
func (s *remoteSyncer) removeVanishedMaps(ctx context.Context, remoteMaps []postgres.MapRecord) error {
	mirrored, err := s.st.ListSyncedMapIDs(ctx, s.remote.ID)
	if err != nil {
		return err
	}

	for _, id := range vanishedMaps(mirrored, remoteMaps) {
		s.remoteLogf("map %s is gone from the remote, deleting it locally", id)

		err := mapdata.Delete(ctx, s.st, s.dataRoot, id)

		switch {
		case errors.Is(err, mapdata.ErrFilesLeft):
			// The row is already gone; leftover files only waste disk.
			s.errf("sync remote %s (%s): remove files of map %s: %v", s.remote.Name, s.remote.ID, id, err)
		case err != nil && !errors.Is(err, postgres.ErrMapNotFound):
			return fmt.Errorf("delete vanished map %s: %w", id, err)
		}

		s.st.PublishEvent(events.Event{Type: events.TypeChange, Entity: events.EntityMap, Action: events.ActionDelete, ID: id.String(), MapID: id.String()})
	}

	return nil
}

// syncOnce mirrors every selected map, bounded by maxConcurrentMapSyncs, and
// deletes the mirrored maps the remote no longer lists.
func (s *remoteSyncer) syncOnce(ctx context.Context) error {
	maps, remoteMaps, err := s.mapsForRemote(ctx)
	if err != nil {
		return err
	}

	if err := s.removeVanishedMaps(ctx, remoteMaps); err != nil {
		return err
	}

	s.remoteLogf("syncing %d remote map(s)", len(maps))

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrentMapSyncs)

	for _, rm := range maps {
		g.Go(func() error {
			if err := s.syncMap(gctx, rm); err != nil {
				// errgroup.Wait only returns the first error, so record each
				// failed map here, the one place its error is logged.
				s.errf("sync map %s (%s): %v", rm.Name, rm.UUID, err)

				return fmt.Errorf("sync map %s: %w", rm.UUID, err)
			}

			return nil
		})
	}

	return g.Wait()
}

// syncMap pulls missing versions before reconciling aliases and
// current_version, which reference them. If the remote races ahead of what's
// pulled, a later tick catches up.
func (s *remoteSyncer) syncMap(ctx context.Context, rm postgres.MapRecord) error {
	change := beginMapChange(ctx, s.st, rm.UUID)

	// A pass that fails part-way still announces what it applied.
	defer change.publish(ctx)

	if _, err := s.st.UpsertSyncedMap(ctx, postgres.SyncedMap{
		ID:               rm.UUID,
		Name:             rm.Name,
		Description:      rm.Description,
		VisibleToAll:     rm.VisibleToAll,
		AnonymousAllowed: rm.AnonymousAllowed,
		SyncRemoteID:     s.remote.ID,
		Actor:            s.actor,
	}); err != nil {
		return fmt.Errorf("upsert local map: %w", err)
	}

	remoteVersions, err := s.client.ListVersions(ctx, rm.UUID)
	if err != nil {
		return fmt.Errorf("list remote versions: %w", err)
	}

	if err := s.pullMissingVersions(ctx, rm, remoteVersions, change); err != nil {
		return err
	}

	if err := s.reconcileMapAliases(ctx, rm.UUID); err != nil {
		return fmt.Errorf("reconcile aliases: %w", err)
	}

	if err := s.syncMapGeoData(ctx, rm.UUID, remoteVersions); err != nil {
		return err
	}

	if rm.CurrentVersion == "" {
		return nil
	}

	if err := s.st.SetSyncedCurrentVersion(ctx, rm.UUID, rm.CurrentVersion); err != nil && !errors.Is(err, postgres.ErrSyncedVersionNotRecorded) {
		return fmt.Errorf("set current version: %w", err)
	}

	return nil
}

// pullMissingVersions marks change as pulled once any version is downloaded.
func (s *remoteSyncer) pullMissingVersions(ctx context.Context, rm postgres.MapRecord, remoteVersions []postgres.MapVersionRecord, change *mapChange) error {
	alreadyLocal, err := s.localVersionSet(ctx, rm.UUID, remoteVersions)
	if err != nil {
		return err
	}

	toPull := versionsToPull(alreadyLocal, remoteVersions)
	if len(toPull) > 0 {
		s.logf("sync map %s (%s): pulling %d new version(s)", rm.Name, rm.UUID, len(toPull))
	}

	for _, v := range toPull {
		if err := s.pullVersion(ctx, rm.UUID, v); err != nil {
			return fmt.Errorf("pull version %s: %w", v.Version, err)
		}

		change.pulled = true
	}

	return nil
}

// syncMapGeoData is split out of syncMap for gocyclo. Groups sync before the
// geo objects whose memberships reference them.
func (s *remoteSyncer) syncMapGeoData(ctx context.Context, mapID uuid.UUID, remoteVersions []postgres.MapVersionRecord) error {
	if err := s.syncMapGeoObjectGroups(ctx, mapID, remoteVersions); err != nil {
		return err
	}

	if err := s.syncMapGeoObjects(ctx, mapID, remoteVersions); err != nil {
		return err
	}

	return s.syncMapLayers(ctx, mapID, remoteVersions)
}

func (s *remoteSyncer) localVersionSet(ctx context.Context, mapID uuid.UUID, remoteVersions []postgres.MapVersionRecord) (map[string]bool, error) {
	alreadyLocal := make(map[string]bool, len(remoteVersions))

	for _, v := range remoteVersions {
		has, err := s.st.HasMapVersion(ctx, mapID, v.Version)
		if err != nil {
			return nil, fmt.Errorf("check local version %s: %w", v.Version, err)
		}

		alreadyLocal[v.Version] = has
	}

	return alreadyLocal, nil
}

// reconcileMapAliases skips an alias whose target isn't pulled yet; a later
// tick picks it up.
func (s *remoteSyncer) reconcileMapAliases(ctx context.Context, mapID uuid.UUID) error {
	remoteAliases, err := s.client.ListAliases(ctx, mapID)
	if err != nil {
		return fmt.Errorf("list remote aliases: %w", err)
	}

	localAliases, err := s.st.ListMapVersionAliases(ctx, mapID)
	if err != nil {
		return fmt.Errorf("list local aliases: %w", err)
	}

	toSet, toDelete := reconcileAliases(localAliases, remoteAliases)
	if len(toSet) > 0 || len(toDelete) > 0 {
		s.logf("sync map %s: setting %d alias(es), deleting %d alias(es)", mapID, len(toSet), len(toDelete))
	}

	// Announce whatever was applied, even if a later alias fails.
	changed := false

	defer func() {
		if changed {
			publishSynced(s.st, events.EntityMapAlias, mapID, "")
		}
	}()

	for _, a := range toSet {
		has, err := s.st.HasMapVersion(ctx, mapID, a.Version)
		if err != nil {
			return fmt.Errorf("check alias target version %s: %w", a.Version, err)
		}

		if !has {
			continue
		}

		if _, err := s.st.SetMapVersionAlias(ctx, mapID, a.Alias, a.Version, s.actor); err != nil {
			return fmt.Errorf("set alias %s: %w", a.Alias, err)
		}

		changed = true
	}

	for _, alias := range toDelete {
		if err := s.st.DeleteMapVersionAlias(ctx, mapID, alias); err != nil {
			return fmt.Errorf("delete alias %s: %w", alias, err)
		}

		changed = true
	}

	return nil
}

func (s *remoteSyncer) syncMapGeoObjects(ctx context.Context, mapID uuid.UUID, remoteVersions []postgres.MapVersionRecord) error {
	if !s.remote.SyncGeoObjects {
		return nil
	}

	for _, v := range remoteVersions {
		if err := s.syncGeoObjectsForVersion(ctx, mapID, v.Version); err != nil {
			return fmt.Errorf("sync geo objects for version %s: %w", v.Version, err)
		}
	}

	return nil
}

func (s *remoteSyncer) syncGeoObjectsForVersion(ctx context.Context, mapID uuid.UUID, version string) error {
	remoteObjs, err := s.client.ListGeoObjects(ctx, mapID, version)
	if err != nil {
		return fmt.Errorf("list remote geo objects: %w", err)
	}

	localObjs, err := s.st.ListGeoObjects(ctx, mapID, version, postgres.GeoObjectFilter{})
	if err != nil {
		return fmt.Errorf("list local geo objects: %w", err)
	}

	toUpsert, toDelete := reconcileGeoObjects(localObjs, remoteObjs)
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		s.logf("sync map %s: upserting %d geo object(s), deleting %d geo object(s) for version %s", mapID, len(toUpsert), len(toDelete), version)
	}

	// One notice per version, even if a later object fails: a sync can touch
	// thousands.
	if len(toUpsert) > 0 || len(toDelete) > 0 {
		defer publishSynced(s.st, events.EntityGeoObject, mapID, version)
	}

	for _, g := range toUpsert {
		if _, err := s.st.UpsertSyncedGeoObject(ctx, g); err != nil {
			return fmt.Errorf("upsert geo object %s: %w", g.UUID, err)
		}
	}

	for _, id := range toDelete {
		if err := s.st.DeleteGeoObject(ctx, mapID, version, id); err != nil && !errors.Is(err, postgres.ErrGeoObjectNotFound) {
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
func (s *remoteSyncer) pullVersion(ctx context.Context, mapID uuid.UUID, v postgres.MapVersionRecord) error {
	has, err := s.st.HasMapVersion(ctx, mapID, v.Version)
	if err != nil {
		return fmt.Errorf("check existing version: %w", err)
	}

	if has {
		return nil
	}

	s.logf("sync map %s: downloading version %s", mapID, v.Version)

	tmpPath, err := s.client.DownloadArchive(ctx, mapID, v.Version)
	if err != nil {
		return fmt.Errorf("download archive: %w", err)
	}
	defer func() { _ = os.Remove(tmpPath) }()

	dir := tilearchive.MapDir(s.dataRoot, mapID)

	stagingDir, err := tilearchive.ExtractArchive(tmpPath, dir)
	if err != nil {
		return fmt.Errorf("extract archive: %w", err)
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if err := tilearchive.WriteTileIndex(stagingDir); err != nil {
		return fmt.Errorf("write tile index: %w", err)
	}

	bounds, err := tilearchive.ComputeBounds(stagingDir)
	if err != nil && !errors.Is(err, tilearchive.ErrNoTiles) {
		return fmt.Errorf("compute bounds: %w", err)
	}

	destDir := filepath.Join(dir, v.Version)

	if err := os.RemoveAll(destDir); err != nil {
		return fmt.Errorf("clear orphaned version dir: %w", err)
	}

	if err := os.Rename(stagingDir, destDir); err != nil {
		return fmt.Errorf("store version: %w", err)
	}

	// Built from the local tiles, like the index, and before step 7, so a
	// failure is retried next tick.
	if err := tilearchive.EnsureArchivesDir(s.dataRoot, s.perms.Dir); err != nil {
		return fmt.Errorf("prepare version archive: %w", err)
	}

	if err := tilearchive.WriteVersionArchive(destDir, tilearchive.MapVersionArchivePath(s.dataRoot, mapID, v.Version), s.perms.File); err != nil {
		return fmt.Errorf("build version archive: %w", err)
	}

	if err := s.st.RecordSyncedMapVersion(ctx, mapID, v.Version, v.CreatedBy, v.CreatedAt, (*postgres.MapVersionBounds)(bounds)); err != nil {
		return fmt.Errorf("record version: %w", err)
	}

	s.logf("sync map %s: version %s pulled successfully", mapID, v.Version)

	return nil
}
