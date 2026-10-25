package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type syncRemoteMapModel struct {
	RemoteID  uuid.UUID `gorm:"column:remote_id;type:uuid;primaryKey"`
	MapUUID   uuid.UUID `gorm:"column:map_uuid;type:uuid;primaryKey"`
	CreatedAt time.Time `gorm:"column:created_at;not null;default:now()"`
}

func (syncRemoteMapModel) TableName() string { return "sync_remote_maps" }

// ListSyncRemoteSelectedMaps returns the maps to mirror when SyncAllMaps is
// false.
func (s *Store) ListSyncRemoteSelectedMaps(ctx context.Context, remoteID uuid.UUID) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}

	err := s.db.WithContext(ctx).Model(&syncRemoteMapModel{}).
		Where("remote_id = ?", remoteID).
		Order("map_uuid").
		Pluck("map_uuid", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("list sync remote selected maps: %w", err)
	}

	return ids, nil
}

// SetSyncRemoteSelectedMaps replaces the selection in one transaction, so a
// concurrent sync never sees it half cleared.
func (s *Store) SetSyncRemoteSelectedMaps(ctx context.Context, remoteID uuid.UUID, mapUUIDs []uuid.UUID) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("remote_id = ?", remoteID).Delete(&syncRemoteMapModel{}).Error; err != nil {
			return fmt.Errorf("clear selected maps: %w", err)
		}

		for _, id := range mapUUIDs {
			if err := tx.Create(&syncRemoteMapModel{RemoteID: remoteID, MapUUID: id}).Error; err != nil {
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
