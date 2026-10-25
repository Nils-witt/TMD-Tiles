package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrSyncRemoteNotFound reports a missing sync remote.
var ErrSyncRemoteNotFound = errors.New("sync remote not found")

// SyncRemote is a tileserve-go instance this server mirrors. Every remote is
// authenticated with this server's own key pair and UUID, which an admin
// registers as an API key on the remote, so there's no per-remote secret to
// store.
type SyncRemote struct {
	ID              uuid.UUID `json:"id" gorm:"column:id;type:uuid;primaryKey"`
	Name            string    `json:"name" gorm:"column:name;not null"`
	BaseURL         string    `json:"baseUrl" gorm:"column:base_url;not null"`
	PollIntervalSec int       `json:"pollIntervalSec" gorm:"column:poll_interval_sec;not null"`
	Enabled         bool      `json:"enabled" gorm:"column:enabled;not null"`
	// SyncAllMaps false mirrors only the selection (see
	// ListSyncRemoteSelectedMaps), plus unseen maps if SyncNewMaps is set.
	SyncAllMaps bool `json:"syncAllMaps" gorm:"column:sync_all_maps;not null"`
	// SyncNewMaps mirrors unseen maps automatically when SyncAllMaps is false.
	SyncNewMaps bool `json:"syncNewMaps" gorm:"column:sync_new_maps;not null;default:false"`
	// SyncGeoObjects also mirrors the synced maps' geo objects.
	SyncGeoObjects bool       `json:"syncGeoObjects" gorm:"column:sync_geo_objects;not null;default:false"`
	LastSyncAt     *time.Time `json:"lastSyncAt,omitempty" gorm:"column:last_sync_at"`
	LastSyncStatus string     `json:"lastSyncStatus" gorm:"column:last_sync_status;not null;default:''"`
	LastSyncError  string     `json:"lastSyncError,omitempty" gorm:"column:last_sync_error;not null;default:''"`
	CreatedAt      time.Time  `json:"createdAt" gorm:"column:created_at;not null;default:now()"`
	UpdatedAt      time.Time  `json:"updatedAt" gorm:"column:updated_at;not null;default:now()"`
	CreatedBy      string     `json:"createdBy" gorm:"column:created_by;not null"`
	UpdatedBy      string     `json:"updatedBy" gorm:"column:updated_by;not null"`
}

// TableName implements the gorm.Tabler interface.
func (SyncRemote) TableName() string { return "sync_remotes" }

// SyncLogEntry is never persisted. It lives here so internal/webserver can name
// it without importing internal/sync.
type SyncLogEntry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// CreateSyncRemote registers a remote. Its map selection is set separately with
// SetSyncRemoteSelectedMaps.
func (s *Store) CreateSyncRemote(ctx context.Context, name, baseURL string, pollIntervalSec int, enabled, syncAllMaps, syncNewMaps, syncGeoObjects bool, createdBy string) (SyncRemote, error) {
	sr := SyncRemote{
		ID:              uuid.Must(uuid.NewV7()),
		Name:            name,
		BaseURL:         baseURL,
		PollIntervalSec: pollIntervalSec,
		Enabled:         enabled,
		SyncAllMaps:     syncAllMaps,
		SyncNewMaps:     syncNewMaps,
		SyncGeoObjects:  syncGeoObjects,
		CreatedBy:       createdBy,
		UpdatedBy:       createdBy,
	}

	if err := s.db.WithContext(ctx).Create(&sr).Error; err != nil {
		return SyncRemote{}, fmt.Errorf("create sync remote: %w", err)
	}

	return sr, nil
}

// ListSyncRemotes returns every sync remote, oldest first.
func (s *Store) ListSyncRemotes(ctx context.Context) ([]SyncRemote, error) {
	remotes := []SyncRemote{}

	if err := s.db.WithContext(ctx).Order("created_at ASC").Find(&remotes).Error; err != nil {
		return nil, fmt.Errorf("list sync remotes: %w", err)
	}

	return remotes, nil
}

// GetSyncRemote returns ErrSyncRemoteNotFound if id doesn't exist.
func (s *Store) GetSyncRemote(ctx context.Context, id uuid.UUID) (SyncRemote, error) {
	var sr SyncRemote

	err := s.db.WithContext(ctx).Where("id = ?", id).Take(&sr).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return SyncRemote{}, ErrSyncRemoteNotFound
	}

	if err != nil {
		return SyncRemote{}, fmt.Errorf("get sync remote: %w", err)
	}

	return sr, nil
}

// UpdateSyncRemote returns ErrSyncRemoteNotFound if id doesn't exist. The map
// selection is updated with SetSyncRemoteSelectedMaps.
func (s *Store) UpdateSyncRemote(ctx context.Context, id uuid.UUID, name, baseURL string, pollIntervalSec int, enabled, syncAllMaps, syncNewMaps, syncGeoObjects bool, updatedBy string) (SyncRemote, error) {
	res := s.db.WithContext(ctx).Model(&SyncRemote{}).Where("id = ?", id).Updates(map[string]any{
		colName:             name,
		"base_url":          baseURL,
		"poll_interval_sec": pollIntervalSec,
		"enabled":           enabled,
		"sync_all_maps":     syncAllMaps,
		"sync_new_maps":     syncNewMaps,
		"sync_geo_objects":  syncGeoObjects,
		colUpdatedBy:        updatedBy,
		colUpdatedAt:        gorm.Expr("now()"),
	})
	if res.Error != nil {
		return SyncRemote{}, fmt.Errorf("update sync remote: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return SyncRemote{}, ErrSyncRemoteNotFound
	}

	var sr SyncRemote
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&sr).Error; err != nil {
		return SyncRemote{}, fmt.Errorf("update sync remote: %w", err)
	}

	return sr, nil
}

// DeleteSyncRemote returns ErrSyncRemoteNotFound if id doesn't exist. Mirrored
// maps keep their data.
func (s *Store) DeleteSyncRemote(ctx context.Context, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ?", id).Delete(&SyncRemote{})
	if res.Error != nil {
		return fmt.Errorf("delete sync remote: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrSyncRemoteNotFound
	}

	return nil
}

// SetSyncRemoteStatus ignores an unknown id, since the remote may have been
// deleted mid-sync.
func (s *Store) SetSyncRemoteStatus(ctx context.Context, id uuid.UUID, status, errMsg string, at time.Time) error {
	err := s.db.WithContext(ctx).Model(&SyncRemote{}).Where("id = ?", id).Updates(map[string]any{
		"last_sync_at":     at,
		"last_sync_status": status,
		"last_sync_error":  errMsg,
	}).Error
	if err != nil {
		return fmt.Errorf("set sync remote status: %w", err)
	}

	return nil
}
