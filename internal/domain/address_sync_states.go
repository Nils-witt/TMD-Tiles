package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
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
