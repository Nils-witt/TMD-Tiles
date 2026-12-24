package domain

import (
	"errors"
	"strings"
	"time"
)

var (
	// ErrUserNotFound reports a missing user.
	ErrUserNotFound = errors.New("user not found")
	// ErrUserOwnsMaps refuses deleting a user who owns maps; transfer them
	// first with UpdateMapOwner.
	ErrUserOwnsMaps = errors.New("user owns one or more maps")
)

// SyncUsername owns everything the sync workers mirror: one account for all
// remotes, so ownership stays stable if a remote is renamed or removed.
const SyncUsername = "sync"

// certificateGuestPrefix marks the username of a certificate guest.
const certificateGuestPrefix = "certificate:"

// CertificateGuest returns the username of a client whose verified certificate
// names commonName, which belongs to no account. A guest holds no permissions,
// so it sees the maps visible to all users.
func CertificateGuest(commonName string) string {
	return certificateGuestPrefix + commonName
}

// IsCertificateGuest reports whether username is a certificate guest's.
func IsCertificateGuest(username string) bool {
	return strings.HasPrefix(username, certificateGuestPrefix)
}

// UserRecord is a user account.
type UserRecord struct {
	// ID is only referenced by maps.owner_id; everything else keys off
	// Username.
	ID                  int64     `json:"-" db:"id"`
	Username            string    `json:"username" db:"username"`
	CanCreate           bool      `json:"canCreate" db:"can_create"`
	CanEdit             bool      `json:"canEdit" db:"can_edit"`
	CanDelete           bool      `json:"canDelete" db:"can_delete"`
	CanEditGeoObjects   bool      `json:"canEditGeoObjects" db:"can_edit_geo_objects"`
	CanDeleteGeoObjects bool      `json:"canDeleteGeoObjects" db:"can_delete_geo_objects"`
	CanViewAll          bool      `json:"canViewAll" db:"can_view_all"`
	CanViewAllVersions  bool      `json:"canViewAllVersions" db:"can_view_all_versions"`
	IsAdmin             bool      `json:"isAdmin" db:"is_admin"`
	OIDCIssuer          string    `json:"-" db:"oidc_issuer"`
	OIDCSubject         string    `json:"-" db:"oidc_subject"`
	CreatedAt           time.Time `json:"createdAt" db:"created_at"`
}

// UserFilter filters ListUsers; its zero value matches every user.
type UserFilter struct {
	Search              string // substring match against username, case-insensitive
	IsAdmin             *bool
	CanCreate           *bool
	CanEdit             *bool
	CanDelete           *bool
	CanEditGeoObjects   *bool
	CanDeleteGeoObjects *bool
	CanViewAll          *bool
	CanViewAllVersions  *bool
}
