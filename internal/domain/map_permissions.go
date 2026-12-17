package domain

import (
	"errors"
	"time"
)

// ErrMapPermissionInvalid reports a map or username that doesn't exist.
var ErrMapPermissionInvalid = errors.New("map or username does not exist")

// MapPermission is a per-map grant. It only adds to the global Permissions,
// never takes away. Every grant implies view. The geo object grants don't
// extend to the map itself, its versions or aliases. CanView only covers the
// current version; CanViewAllVersions extends it to all.
type MapPermission struct {
	CanView             bool
	CanEdit             bool
	CanDelete           bool
	CanEditGeoObjects   bool
	CanDeleteGeoObjects bool
	CanViewAllVersions  bool
}

// GrantsVisibility reports whether mp, on its own, is enough to make its
// map visible to its holder: any of the six grants implies view.
func (mp MapPermission) GrantsVisibility() bool {
	return mp.CanView || mp.GrantsAllVersions()
}

// GrantsAllVersions also counts the edit and delete grants, since they act on
// versions other than the current one.
func (mp MapPermission) GrantsAllVersions() bool {
	return mp.CanEdit || mp.CanDelete || mp.CanEditGeoObjects || mp.CanDeleteGeoObjects || mp.CanViewAllVersions
}

// MapPermissionRecord is a persisted per-map grant.
type MapPermissionRecord struct {
	Username            string    `json:"username" db:"username"`
	CanView             bool      `json:"canView" db:"can_view"`
	CanEdit             bool      `json:"canEdit" db:"can_edit"`
	CanDelete           bool      `json:"canDelete" db:"can_delete"`
	CanEditGeoObjects   bool      `json:"canEditGeoObjects" db:"can_edit_geo_objects"`
	CanDeleteGeoObjects bool      `json:"canDeleteGeoObjects" db:"can_delete_geo_objects"`
	CanViewAllVersions  bool      `json:"canViewAllVersions" db:"can_view_all_versions"`
	GrantedAt           time.Time `json:"grantedAt" db:"granted_at"`
	GrantedBy           string    `json:"grantedBy" db:"granted_by"`
}

// MapPermissionEntry pairs a grant with its map, for auditing grants across
// every map.
type MapPermissionEntry struct {
	Map        MapRecord           `json:"map"`
	Permission MapPermissionRecord `json:"permission"`
}

// MapAccess is what one caller may do with one map, so that a client can
// offer only the actions the server would allow. It mirrors the checks of the
// write routes; the server still enforces them on every request.
type MapAccess struct {
	// CanEdit covers the map's settings and its version aliases.
	CanEdit   bool `json:"canEdit"`
	CanDelete bool `json:"canDelete"`
	// CanUploadVersion covers uploading versions and changing their GeoJSON
	// layers.
	CanUploadVersion    bool `json:"canUploadVersion"`
	CanEditGeoObjects   bool `json:"canEditGeoObjects"`
	CanDeleteGeoObjects bool `json:"canDeleteGeoObjects"`
	// CanManage covers the map's grants and transferring its ownership.
	CanManage bool `json:"canManage"`
}

// FullMapAccess is the access of an admin or the map's owner.
func FullMapAccess() MapAccess {
	return MapAccess{
		CanEdit: true, CanDelete: true, CanUploadVersion: true,
		CanEditGeoObjects: true, CanDeleteGeoObjects: true, CanManage: true,
	}
}
