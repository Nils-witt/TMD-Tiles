package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListSyncRemoteSelectedMaps returns the maps to mirror when SyncAllMaps is
// false.
func (s *Store) ListSyncRemoteSelectedMaps(ctx context.Context, remoteID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := queryColumn[uuid.UUID](ctx, s.db, `SELECT map_uuid FROM sync_remote_maps WHERE remote_id = $1 ORDER BY map_uuid`, remoteID)
	if err != nil {
		return nil, fmt.Errorf("list sync remote selected maps: %w", err)
	}

	return ids, nil
}

// SetSyncRemoteSelectedMaps replaces the selection in one transaction, so a
// concurrent sync never sees it half cleared.
func (s *Store) SetSyncRemoteSelectedMaps(ctx context.Context, remoteID uuid.UUID, mapUUIDs []uuid.UUID) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM sync_remote_maps WHERE remote_id = $1`, remoteID); err != nil {
			return fmt.Errorf("clear selected maps: %w", err)
		}

		for _, id := range mapUUIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO sync_remote_maps (remote_id, map_uuid) VALUES ($1, $2)`, remoteID, id); err != nil {
				return fmt.Errorf("insert selected map %s: %w", id, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("update selected maps: %w", err)
	}

	return nil
}
