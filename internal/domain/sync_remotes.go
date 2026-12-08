package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrSyncRemoteNotFound reports a missing sync remote.
var ErrSyncRemoteNotFound = errors.New("sync remote not found")

// SyncRemote is a tile server instance this server mirrors. Every remote is
// authenticated with this server's own key pair and UUID, which an admin
// registers as an API key on the remote, so there's no per-remote secret to
// store.
type SyncRemote struct {
	ID              uuid.UUID `json:"id" db:"id"`
	Name            string    `json:"name" db:"name"`
	BaseURL         string    `json:"baseUrl" db:"base_url"`
	PollIntervalSec int       `json:"pollIntervalSec" db:"poll_interval_sec"`
	Enabled         bool      `json:"enabled" db:"enabled"`
	// SyncAllMaps false mirrors only the selection (see
	// ListSyncRemoteSelectedMaps), plus unseen maps if SyncNewMaps is set.
	SyncAllMaps bool `json:"syncAllMaps" db:"sync_all_maps"`
	// SyncNewMaps mirrors unseen maps automatically when SyncAllMaps is false.
	SyncNewMaps bool `json:"syncNewMaps" db:"sync_new_maps"`
	// SyncGeoObjects also mirrors the synced maps' geo objects.
	SyncGeoObjects bool       `json:"syncGeoObjects" db:"sync_geo_objects"`
	LastSyncAt     *time.Time `json:"lastSyncAt,omitempty" db:"last_sync_at"`
	LastSyncStatus string     `json:"lastSyncStatus" db:"last_sync_status"`
	LastSyncError  string     `json:"lastSyncError,omitempty" db:"last_sync_error"`
	CreatedAt      time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt      time.Time  `json:"updatedAt" db:"updated_at"`
	CreatedBy      string     `json:"createdBy" db:"created_by"`
	UpdatedBy      string     `json:"updatedBy" db:"updated_by"`
}

// SyncLogEntry is never persisted. It lives here so internal/delivery/http/handler can name
// it without importing internal/sync.
type SyncLogEntry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// SyncRemoteInput holds the writable settings of a sync remote for
// CreateSyncRemote and UpdateSyncRemote. The map selection is not part of it;
// see SetSyncRemoteSelectedMaps.
type SyncRemoteInput struct {
	Name            string
	BaseURL         string
	PollIntervalSec int
	Enabled         bool
	SyncAllMaps     bool
	SyncNewMaps     bool
	SyncGeoObjects  bool
	// Actor is recorded as updated_by, and as created_by on create.
	Actor string
}
