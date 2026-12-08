package postgres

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
	_, err := s.db.Exec(ctx, `
		INSERT INTO maps (uuid, name, description, current_version, visible_to_all, anonymous_allowed, sync_remote_id, created_by, updated_by, owner_id)
		VALUES ($1, $2, $3, '', $4, $5, $6, $7, $7, (SELECT id FROM users WHERE username = $7))
		ON CONFLICT (uuid) DO UPDATE
		SET name = EXCLUDED.name, description = EXCLUDED.description, visible_to_all = EXCLUDED.visible_to_all,
			anonymous_allowed = EXCLUDED.anonymous_allowed, sync_remote_id = EXCLUDED.sync_remote_id,
			updated_by = EXCLUDED.updated_by, updated_at = now()
	`, sm.ID, sm.Name, sm.Description, sm.VisibleToAll, sm.AnonymousAllowed, sm.SyncRemoteID, sm.Actor)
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
	ids, err := queryColumn[uuid.UUID](ctx, s.db, `SELECT uuid FROM maps WHERE sync_remote_id = $1`, remoteID)
	if err != nil {
		return nil, fmt.Errorf("list synced map ids: %w", err)
	}

	return ids, nil
}

// HasMapVersion lets a resumed sync skip already pulled versions.
func (s *Store) HasMapVersion(ctx context.Context, id uuid.UUID, version string) (bool, error) {
	var exists bool

	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM map_versions WHERE map_uuid = $1 AND version = $2)`, id, version).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check map version: %w", err)
	}

	return exists, nil
}

// RecordSyncedMapVersion keeps the remote's version number, createdAt and
// createdBy, and does nothing if the version exists, so it is safe after a
// crash mid-sync. bounds is computed locally, not trusted from the remote.
func (s *Store) RecordSyncedMapVersion(ctx context.Context, id uuid.UUID, version, createdBy string, createdAt time.Time, bounds *MapVersionBounds) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO map_versions (map_uuid, version, created_by, created_at, bounds)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (map_uuid, version) DO NOTHING
	`, id, version, createdBy, createdAt, bounds)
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
	tag, err := s.db.Exec(ctx, `
		UPDATE maps SET current_version = $2, updated_at = now()
		WHERE uuid = $1 AND EXISTS (
			SELECT 1 FROM map_versions WHERE map_uuid = $1 AND version = $2
		)
	`, id, version)
	if err != nil {
		return fmt.Errorf("set synced current version: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrSyncedVersionNotRecorded
	}

	s.mapCache.invalidate(id)
	s.currentVersionCache.invalidate(id)

	return nil
}
