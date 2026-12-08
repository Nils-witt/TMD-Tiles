package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

const syncRemoteColumns = `id, name, base_url, poll_interval_sec, enabled, sync_all_maps, sync_new_maps, sync_geo_objects,
	last_sync_at, last_sync_status, last_sync_error, created_at, updated_at, created_by, updated_by`

// CreateSyncRemote registers a remote. Its map selection is set separately with
// SetSyncRemoteSelectedMaps.
func (s *Store) CreateSyncRemote(ctx context.Context, in domain.SyncRemoteInput) (domain.SyncRemote, error) {
	sr, err := queryOne[domain.SyncRemote](ctx, s.db, `
		INSERT INTO sync_remotes (id, name, base_url, poll_interval_sec, enabled, sync_all_maps, sync_new_maps,
			sync_geo_objects, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		RETURNING `+syncRemoteColumns,
		uuid.Must(uuid.NewV7()), in.Name, in.BaseURL, in.PollIntervalSec, in.Enabled, in.SyncAllMaps, in.SyncNewMaps,
		in.SyncGeoObjects, in.Actor)
	if err != nil {
		return domain.SyncRemote{}, fmt.Errorf("create sync remote: %w", err)
	}

	return sr, nil
}

// ListSyncRemotes returns every sync remote, oldest first.
func (s *Store) ListSyncRemotes(ctx context.Context) ([]domain.SyncRemote, error) {
	remotes, err := queryAll[domain.SyncRemote](ctx, s.db, `SELECT `+syncRemoteColumns+` FROM sync_remotes ORDER BY created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list sync remotes: %w", err)
	}

	return remotes, nil
}

// GetSyncRemote returns ErrSyncRemoteNotFound if id doesn't exist.
func (s *Store) GetSyncRemote(ctx context.Context, id uuid.UUID) (domain.SyncRemote, error) {
	sr, err := queryOne[domain.SyncRemote](ctx, s.db, `SELECT `+syncRemoteColumns+` FROM sync_remotes WHERE id = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SyncRemote{}, domain.ErrSyncRemoteNotFound
	}

	if err != nil {
		return domain.SyncRemote{}, fmt.Errorf("get sync remote: %w", err)
	}

	return sr, nil
}

// UpdateSyncRemote returns ErrSyncRemoteNotFound if id doesn't exist. The map
// selection is updated with SetSyncRemoteSelectedMaps.
func (s *Store) UpdateSyncRemote(ctx context.Context, id uuid.UUID, in domain.SyncRemoteInput) (domain.SyncRemote, error) {
	sr, err := queryOne[domain.SyncRemote](ctx, s.db, `
		UPDATE sync_remotes SET name = $2, base_url = $3, poll_interval_sec = $4, enabled = $5, sync_all_maps = $6,
			sync_new_maps = $7, sync_geo_objects = $8, updated_by = $9, updated_at = now()
		WHERE id = $1
		RETURNING `+syncRemoteColumns,
		id, in.Name, in.BaseURL, in.PollIntervalSec, in.Enabled, in.SyncAllMaps, in.SyncNewMaps, in.SyncGeoObjects, in.Actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SyncRemote{}, domain.ErrSyncRemoteNotFound
	}

	if err != nil {
		return domain.SyncRemote{}, fmt.Errorf("update sync remote: %w", err)
	}

	return sr, nil
}

// DeleteSyncRemote returns ErrSyncRemoteNotFound if id doesn't exist. Mirrored
// maps keep their data.
func (s *Store) DeleteSyncRemote(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM sync_remotes WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete sync remote: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return domain.ErrSyncRemoteNotFound
	}

	return nil
}

// SetSyncRemoteStatus ignores an unknown id, since the remote may have been
// deleted mid-sync.
func (s *Store) SetSyncRemoteStatus(ctx context.Context, id uuid.UUID, status, errMsg string, at time.Time) error {
	_, err := s.db.Exec(ctx, `
		UPDATE sync_remotes SET last_sync_at = $2, last_sync_status = $3, last_sync_error = $4 WHERE id = $1
	`, id, at, status, errMsg)
	if err != nil {
		return fmt.Errorf("set sync remote status: %w", err)
	}

	return nil
}
