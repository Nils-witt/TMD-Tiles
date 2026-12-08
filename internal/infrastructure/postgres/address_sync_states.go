package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// SetAddressSyncState records state for its map, replacing any earlier one.
func (s *Store) SetAddressSyncState(ctx context.Context, state domain.AddressSyncState) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO address_sync_states (map_uuid, last_sync_at, status, message, synced, skipped)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (map_uuid) DO UPDATE
		SET last_sync_at = EXCLUDED.last_sync_at, status = EXCLUDED.status, message = EXCLUDED.message,
			synced = EXCLUDED.synced, skipped = EXCLUDED.skipped
	`, state.MapUUID, state.LastSyncAt, state.Status, state.Message, state.Synced, state.Skipped)
	if err != nil {
		return fmt.Errorf("set address sync state: %w", err)
	}

	return nil
}

// GetAddressSyncState returns ErrAddressSyncStateNotFound if mapID hasn't
// been pushed yet.
func (s *Store) GetAddressSyncState(ctx context.Context, mapID uuid.UUID) (domain.AddressSyncState, error) {
	state, err := queryOne[domain.AddressSyncState](ctx, s.db, `
		SELECT map_uuid, last_sync_at, status, message, synced, skipped FROM address_sync_states WHERE map_uuid = $1
	`, mapID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AddressSyncState{}, domain.ErrAddressSyncStateNotFound
	}

	if err != nil {
		return domain.AddressSyncState{}, fmt.Errorf("get address sync state: %w", err)
	}

	return state, nil
}

// DeleteAddressSyncState is a no-op if mapID has no state.
func (s *Store) DeleteAddressSyncState(ctx context.Context, mapID uuid.UUID) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM address_sync_states WHERE map_uuid = $1`, mapID); err != nil {
		return fmt.Errorf("delete address sync state: %w", err)
	}

	return nil
}

// ListAddressSyncMaps returns the maps whose geo objects are pushed to the
// address server.
func (s *Store) ListAddressSyncMaps(ctx context.Context) ([]domain.MapRecord, error) {
	maps, err := queryAll[domain.MapRecord](ctx, s.db, mapSelect+` WHERE maps.address_sync_enabled ORDER BY maps.created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list address sync maps: %w", err)
	}

	return maps, nil
}
