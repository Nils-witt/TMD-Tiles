package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrGroupNotFound reports a missing group.
	ErrGroupNotFound = errors.New("group not found")
	// ErrGroupExists reports a group name that is already taken.
	ErrGroupExists = errors.New("group already exists")
)

// GroupRecord is a group whose permissions are OR'd into every member's own.
// Membership is derived from OIDCGroupClaim on every login (see group_membership.go).
type GroupRecord struct {
	ID                  uuid.UUID `json:"id" db:"id"`
	Name                string    `json:"name" db:"name"`
	CanCreate           bool      `json:"canCreate" db:"can_create"`
	CanEdit             bool      `json:"canEdit" db:"can_edit"`
	CanDelete           bool      `json:"canDelete" db:"can_delete"`
	CanEditGeoObjects   bool      `json:"canEditGeoObjects" db:"can_edit_geo_objects"`
	CanDeleteGeoObjects bool      `json:"canDeleteGeoObjects" db:"can_delete_geo_objects"`
	CanViewAll          bool      `json:"canViewAll" db:"can_view_all"`
	CanViewAllVersions  bool      `json:"canViewAllVersions" db:"can_view_all_versions"`
	IsAdmin             bool      `json:"isAdmin" db:"is_admin"`
	OIDCGroupClaim      string    `json:"oidcGroupClaim" db:"oidc_group_claim"`
	CreatedAt           time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt           time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy           string    `json:"createdBy" db:"created_by"`
	UpdatedBy           string    `json:"updatedBy" db:"updated_by"`
}

// GroupFilter filters ListGroups; its zero value matches every group.
type GroupFilter struct {
	Search string // substring match against name, case-insensitive
}

// GroupName is a group as the sharing dialog lists it, without what the group
// grants.
type GroupName struct {
	ID   uuid.UUID `json:"id" db:"id"`
	Name string    `json:"name" db:"name"`
}
