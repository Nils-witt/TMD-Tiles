package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	MapUUID    uuid.UUID `json:"-" gorm:"column:map_uuid;type:uuid;primaryKey"`
	LastSyncAt time.Time `json:"lastSyncAt" gorm:"column:last_sync_at;not null"`
	Status     string    `json:"status" gorm:"column:status;not null"`
	// Message explains an error, or names the geo objects that were skipped.
	Message string `json:"message" gorm:"column:message;not null;default:''"`
	// Synced counts the geo objects present on the address server after the
	// run, and Skipped those that couldn't be matched to one of its streets.
	Synced  int `json:"synced" gorm:"column:synced;not null;default:0"`
	Skipped int `json:"skipped" gorm:"column:skipped;not null;default:0"`
}

// TableName implements the gorm.Tabler interface.
func (AddressSyncState) TableName() string { return "address_sync_states" }

// SetAddressSyncState records state for its map, replacing any earlier one.
func (s *Store) SetAddressSyncState(ctx context.Context, state AddressSyncState) error {
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&state).Error
	if err != nil {
		return fmt.Errorf("set address sync state: %w", err)
	}

	return nil
}

// GetAddressSyncState returns ErrAddressSyncStateNotFound if mapID hasn't
// been pushed yet.
func (s *Store) GetAddressSyncState(ctx context.Context, mapID uuid.UUID) (AddressSyncState, error) {
	var state AddressSyncState

	err := s.db.WithContext(ctx).Where("map_uuid = ?", mapID).Take(&state).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return AddressSyncState{}, ErrAddressSyncStateNotFound
	}

	if err != nil {
		return AddressSyncState{}, fmt.Errorf("get address sync state: %w", err)
	}

	return state, nil
}

// DeleteAddressSyncState is a no-op if mapID has no state.
func (s *Store) DeleteAddressSyncState(ctx context.Context, mapID uuid.UUID) error {
	if err := s.db.WithContext(ctx).Where("map_uuid = ?", mapID).Delete(&AddressSyncState{}).Error; err != nil {
		return fmt.Errorf("delete address sync state: %w", err)
	}

	return nil
}

// ListAddressSyncMaps returns the maps whose geo objects are pushed to the
// address server.
func (s *Store) ListAddressSyncMaps(ctx context.Context) ([]MapRecord, error) {
	maps := []MapRecord{}

	err := mapOwnerJoin(s.db.WithContext(ctx)).
		Where("maps.address_sync_enabled").
		Order("maps.created_at ASC").
		Find(&maps).Error
	if err != nil {
		return nil, fmt.Errorf("list address sync maps: %w", err)
	}

	return maps, nil
}
