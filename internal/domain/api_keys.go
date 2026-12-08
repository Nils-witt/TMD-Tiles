package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrInvalidAPIKey reports an API key JWT naming an unknown or revoked key.
	ErrInvalidAPIKey = errors.New("invalid or revoked api key")
	// ErrAPIKeyNotFound reports a missing API key.
	ErrAPIKeyNotFound = errors.New("api key not found")
	// ErrInvalidPublicKeyPEM reports a public key that isn't a PEM RSA key of
	// at least minRSAKeyBits.
	ErrInvalidPublicKeyPEM = errors.New("public key must be a PEM-encoded RSA public key of at least 2048 bits")
	// ErrAPIKeyIDExists reports an API key id that is already registered.
	ErrAPIKeyIDExists = errors.New("api key id already exists")
)

// APIKeyRecord is an API key. ID is the JWT `kid` its holder signs with; only
// the holder's public key is stored, never a secret.
type APIKeyRecord struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	PublicKeyPEM string     `json:"-" db:"public_key_pem"`
	Username     string     `json:"username" db:"username"`
	Name         string     `json:"name" db:"name"`
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
	CreatedBy    string     `json:"createdBy" db:"created_by"`
	LastUsedAt   *time.Time `json:"lastUsedAt,omitempty" db:"last_used_at"`
	RevokedAt    *time.Time `json:"-" db:"revoked_at"`
	// Scoped, once true, only ever narrows access (see api_key_scopes.go).
	Scoped bool `json:"scoped" db:"scoped"`
}
