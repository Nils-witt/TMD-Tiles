package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrAPIKeyScopeInvalid reports a scope naming a map that doesn't exist.
var ErrAPIKeyScopeInvalid = errors.New("map does not exist")

// APIKeyScopeRecord is one map in an API key's scope. Empty Versions means
// every version.
type APIKeyScopeRecord struct {
	MapUUID   uuid.UUID `json:"mapUuid" db:"map_uuid"`
	Versions  []string  `json:"versions,omitempty" db:"versions"`
	GrantedAt time.Time `json:"grantedAt" db:"granted_at"`
}
