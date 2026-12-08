package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Address sync outcomes stored in AddressSyncState.Status.
const (
	AddressSyncStatusOK    = "ok"
	AddressSyncStatusError = "error"
)

// ErrAddressSyncStateNotFound reports a map that hasn't been pushed to the
// address server yet.
var ErrAddressSyncStateNotFound = errors.New("address sync state not found")

// AddressSyncState is the outcome of a map's last push to the address server.
// It lives apart from maps so frequent status writes don't touch the cached
// map rows.
type AddressSyncState struct {
	MapUUID    uuid.UUID `json:"-" db:"map_uuid"`
	LastSyncAt time.Time `json:"lastSyncAt" db:"last_sync_at"`
	Status     string    `json:"status" db:"status"`
	// Message explains an error, or names the geo objects that were skipped.
	Message string `json:"message" db:"message"`
	// Synced counts the geo objects present on the address server after the
	// run, and Skipped those that couldn't be matched to one of its streets.
	Synced  int `json:"synced" db:"synced"`
	Skipped int `json:"skipped" db:"skipped"`
}

// SetAddressSyncState records state for its map, replacing any earlier one.
func (s *Store) SetAddressSyncState(ctx context.Context, state AddressSyncState) error {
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
func (s *Store) GetAddressSyncState(ctx context.Context, mapID uuid.UUID) (AddressSyncState, error) {
	state, err := queryOne[AddressSyncState](ctx, s.db, `
		SELECT map_uuid, last_sync_at, status, message, synced, skipped FROM address_sync_states WHERE map_uuid = $1
	`, mapID)
	if errors.Is(err, pgx.ErrNoRows) {
		return AddressSyncState{}, ErrAddressSyncStateNotFound
	}

	if err != nil {
		return AddressSyncState{}, fmt.Errorf("get address sync state: %w", err)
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
func (s *Store) ListAddressSyncMaps(ctx context.Context) ([]MapRecord, error) {
	maps, err := queryAll[MapRecord](ctx, s.db, mapSelect+` WHERE maps.address_sync_enabled ORDER BY maps.created_at ASC`)
	if err != nil {
		return nil, fmt.Errorf("list address sync maps: %w", err)
	}

	return maps, nil
}
