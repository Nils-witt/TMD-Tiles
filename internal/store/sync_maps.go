package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// SyncedMap holds the fields of a mirrored map for UpsertSyncedMap.
type SyncedMap struct {
	// ID is the map's UUID on the remote.
	ID               uuid.UUID
	Name             string
	Description      string
	VisibleToAll     bool
	AnonymousAllowed bool
	SyncRemoteID     uuid.UUID
	// Actor is recorded as updated_by, and as created_by and owner on insert.
	Actor string
}

// UpsertSyncedMap mirrors a map under the remote's UUID, so no ID-mapping table
// is needed. Every sync re-applies name, description and visibility.
// current_version is left to SetSyncedCurrentVersion.
func (s *Store) UpsertSyncedMap(ctx context.Context, sm SyncedMap) (MapRecord, error) {
	// owner_id is only set on insert, so a local ownership transfer survives
	// later syncs.
	err := s.db.WithContext(ctx).Exec(`
		INSERT INTO maps (uuid, name, description, current_version, visible_to_all, anonymous_allowed, sync_remote_id, created_by, updated_by, owner_id)
		VALUES (?, ?, ?, '', ?, ?, ?, ?, ?, (SELECT id FROM users WHERE username = ?))
		ON CONFLICT (uuid) DO UPDATE
		SET name = ?, description = ?, visible_to_all = ?, anonymous_allowed = ?, sync_remote_id = ?, updated_by = ?, updated_at = now()
	`, sm.ID, sm.Name, sm.Description, sm.VisibleToAll, sm.AnonymousAllowed, sm.SyncRemoteID, sm.Actor, sm.Actor, sm.Actor,
		sm.Name, sm.Description, sm.VisibleToAll, sm.AnonymousAllowed, sm.SyncRemoteID, sm.Actor).Error
	if err != nil {
		return MapRecord{}, fmt.Errorf("upsert synced map: %w", err)
	}

	s.mapCache.invalidate(sm.ID)
	s.currentVersionCache.invalidate(sm.ID)

	return loadMapWithOwner(ctx, s.db, sm.ID)
}

// ListSyncedMapIDs includes maps the remote's selection no longer covers: they
// stay mirrored until the remote stops listing them.
func (s *Store) ListSyncedMapIDs(ctx context.Context, remoteID uuid.UUID) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}

	err := s.db.WithContext(ctx).Model(&MapRecord{}).
		Where("sync_remote_id = ?", remoteID).
		Pluck("uuid", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("list synced map ids: %w", err)
	}

	return ids, nil
}

// HasMapVersion lets a resumed sync skip already pulled versions.
func (s *Store) HasMapVersion(ctx context.Context, id uuid.UUID, version string) (bool, error) {
	var exists bool

	err := s.db.WithContext(ctx).Raw(`SELECT EXISTS(SELECT 1 FROM map_versions WHERE map_uuid = ? AND version = ?)`, id, version).Row().Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check map version: %w", err)
	}

	return exists, nil
}

// RecordSyncedMapVersion keeps the remote's version number, createdAt and
// createdBy, and does nothing if the version exists, so it is safe after a
// crash mid-sync. bounds is computed locally, not trusted from the remote.
func (s *Store) RecordSyncedMapVersion(ctx context.Context, id uuid.UUID, version, createdBy string, createdAt time.Time, bounds *MapVersionBounds) error {
	err := s.db.WithContext(ctx).Exec(`
		INSERT INTO map_versions (map_uuid, version, created_by, created_at, bounds)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (map_uuid, version) DO NOTHING
	`, id, version, createdBy, createdAt, bounds).Error
	if err != nil {
		return fmt.Errorf("record synced map version: %w", err)
	}

	return nil
}

// ErrSyncedVersionNotRecorded keeps current_version from pointing at a version
// that isn't synced.
var ErrSyncedVersionNotRecorded = errors.New("version not recorded locally")

// SetSyncedCurrentVersion returns ErrSyncedVersionNotRecorded unless version is
// recorded locally. A remote whose current version races ahead of the download
// is picked up on a later tick.
func (s *Store) SetSyncedCurrentVersion(ctx context.Context, id uuid.UUID, version string) error {
	res := s.db.WithContext(ctx).Exec(`
		UPDATE maps SET current_version = ?, updated_at = now()
		WHERE uuid = ? AND EXISTS (
			SELECT 1 FROM map_versions WHERE map_uuid = ? AND version = ?
		)
	`, version, id, id, version)
	if res.Error != nil {
		return fmt.Errorf("set synced current version: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrSyncedVersionNotRecorded
	}

	s.mapCache.invalidate(id)
	s.currentVersionCache.invalidate(id)

	return nil
}
