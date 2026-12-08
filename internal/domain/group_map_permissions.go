package domain

import (
	"time"

	"github.com/google/uuid"
)

// GroupMapPermissionRecord is a per-map grant every member of the group
// inherits.
type GroupMapPermissionRecord struct {
	GroupID             uuid.UUID `json:"groupId" db:"group_id"`
	CanView             bool      `json:"canView" db:"can_view"`
	CanEdit             bool      `json:"canEdit" db:"can_edit"`
	CanDelete           bool      `json:"canDelete" db:"can_delete"`
	CanEditGeoObjects   bool      `json:"canEditGeoObjects" db:"can_edit_geo_objects"`
	CanDeleteGeoObjects bool      `json:"canDeleteGeoObjects" db:"can_delete_geo_objects"`
	CanViewAllVersions  bool      `json:"canViewAllVersions" db:"can_view_all_versions"`
	GrantedAt           time.Time `json:"grantedAt" db:"granted_at"`
	GrantedBy           string    `json:"grantedBy" db:"granted_by"`
}
