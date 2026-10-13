package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// UpsertSyncedMap creates or overwrites a locally-mirrored map under the
// remote's own UUID (never a fresh uuid.NewV7(), unlike CreateMap) — the
// simplest possible full mirror, with no separate ID-mapping table needed.
// Every sync tick re-applies name/description/visibility from the remote, so
// a synced map's visibility is not independently editable locally.
// current_version is deliberately left untouched here; see
// SetSyncedCurrentVersion.
func (s *Store) UpsertSyncedMap(ctx context.Context, id uuid.UUID, name, description string, visibleToAll, anonymousAllowed bool, syncRemoteID uuid.UUID, actor string) (MapRecord, error) {
	// owner_id is deliberately absent from the ON CONFLICT SET list: it's
	// resolved from actor on first insert only, so a later local ownership
	// transfer (see UpdateMapOwner) survives subsequent sync ticks
	// re-applying name/description/visibility from the remote.
	err := s.db.WithContext(ctx).Exec(`
		INSERT INTO maps (uuid, name, description, current_version, visible_to_all, anonymous_allowed, sync_remote_id, created_by, updated_by, owner_id)
		VALUES (?, ?, ?, '', ?, ?, ?, ?, ?, (SELECT id FROM users WHERE username = ?))
		ON CONFLICT (uuid) DO UPDATE
		SET name = ?, description = ?, visible_to_all = ?, anonymous_allowed = ?, sync_remote_id = ?, updated_by = ?, updated_at = now()
	`, id, name, description, visibleToAll, anonymousAllowed, syncRemoteID, actor, actor, actor,
		name, description, visibleToAll, anonymousAllowed, syncRemoteID, actor).Error
	if err != nil {
		return MapRecord{}, fmt.Errorf("upsert synced map: %w", err)
	}

	s.mapCache.invalidate(id)
	s.currentVersionCache.invalidate(id)

	return loadMapWithOwner(ctx, s.db, id)
}

// ListSyncedMapIDs returns the UUIDs of every local map mirrored from
// remoteID (see UpsertSyncedMap) — including ones the remote's map
// selection no longer covers, since they stay mirrored until the remote
// itself stops listing them.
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

// HasMapVersion reports whether version is already recorded locally for id.
// Checked BEFORE downloading a version's archive, so a sync resumed after a
// crash or restart never redundantly re-pulls an already-synced version.
func (s *Store) HasMapVersion(ctx context.Context, id uuid.UUID, version string) (bool, error) {
	var exists bool

	err := s.db.WithContext(ctx).Raw(`SELECT EXISTS(SELECT 1 FROM map_versions WHERE map_uuid = ? AND version = ?)`, id, version).Row().Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check map version: %w", err)
	}

	return exists, nil
}

// RecordSyncedMapVersion idempotently records a specific, caller-supplied
// version for id — unlike IncrementMapVersion, which always computes and
// assigns the next auto-incrementing version, this preserves the remote's
// original version number, createdAt, and createdBy for historical
// fidelity. It is a no-op if the version is already recorded (ON CONFLICT
// DO NOTHING), so it's safe to call again after a crash mid-sync. bounds is
// computed locally from the extracted tiles rather than trusted from the
// remote (nil if the version has no tiles).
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

// ErrSyncedVersionNotRecorded is returned by SetSyncedCurrentVersion when
// version hasn't been recorded locally yet (via RecordSyncedMapVersion) —
// current_version must never point at a version that isn't actually synced.
var ErrSyncedVersionNotRecorded = errors.New("version not recorded locally")

// SetSyncedCurrentVersion advances id's current_version to version, but only
// if version is already present in its local map_versions history —
// otherwise it returns ErrSyncedVersionNotRecorded without changing
// anything. This lets the sync worker safely call it once a map's versions
// have been pulled, even if the remote's own current_version races ahead of
// what's been fully downloaded: that just gets picked up on a later tick.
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
