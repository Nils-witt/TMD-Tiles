package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrUploadSessionNotFound reports an unknown upload session, or one of
	// another user or map.
	ErrUploadSessionNotFound = errors.New("upload session not found")
	// ErrUploadSessionExpired reports a session past its expiry; its data is
	// deleted, or about to be.
	ErrUploadSessionExpired = errors.New("upload session expired")
	// ErrUploadSessionBusy reports a session another request is writing to or
	// completing.
	ErrUploadSessionBusy = errors.New("upload session is in use by another request")
	// ErrUploadOffsetMismatch reports a chunk that doesn't start where the
	// received data ends.
	ErrUploadOffsetMismatch = errors.New("upload offset does not match the received data")
	// ErrUploadIncomplete reports completing a session before all its bytes
	// arrived.
	ErrUploadIncomplete = errors.New("upload is not complete")
	// ErrUploadSessionLimit reports a user with too many open sessions.
	ErrUploadSessionLimit = errors.New("too many open upload sessions")
)

// UploadSession is a resumable upload of a map version's archive. Offset is
// how many bytes have been received and stored; the version only exists once
// the session is completed, before ExpiresAt.
type UploadSession struct {
	ID        uuid.UUID `json:"id" db:"id"`
	MapID     uuid.UUID `json:"mapId" db:"map_uuid"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	Size      int64     `json:"size" db:"size"`
	SHA256    string    `json:"sha256" db:"sha256"`
	Offset    int64     `json:"offset" db:"received"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	ExpiresAt time.Time `json:"expiresAt" db:"expires_at"`
}

// NewUploadSession is what CreateUploadSession needs. SHA256 is the lowercase
// hex digest the whole archive must have.
type NewUploadSession struct {
	MapID     uuid.UUID
	CreatedBy string
	Size      int64
	SHA256    string
	TTL       time.Duration
	// MaxOpen caps the creator's sessions that haven't expired.
	MaxOpen int
}
