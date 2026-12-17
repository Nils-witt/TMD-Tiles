package domain

// Permissions are a user's global capabilities. The geo object flags don't
// extend to the map itself, its versions or aliases.
type Permissions struct {
	CanCreate           bool `json:"canCreate"`
	CanEdit             bool `json:"canEdit"`
	CanDelete           bool `json:"canDelete"`
	CanEditGeoObjects   bool `json:"canEditGeoObjects"`
	CanDeleteGeoObjects bool `json:"canDeleteGeoObjects"`
	CanViewAll          bool `json:"canViewAll"`
	// Without CanViewAllVersions (or a flag in GrantsAllVersions), viewers only
	// get a map's current version.
	CanViewAllVersions bool `json:"canViewAllVersions"`
	IsAdmin            bool `json:"isAdmin"`
}

// Effective returns p as it applies: an admin holds every permission, whatever
// their other flags say.
func (p Permissions) Effective() Permissions {
	if !p.IsAdmin {
		return p
	}

	return Permissions{
		CanCreate:           true,
		CanEdit:             true,
		CanDelete:           true,
		CanEditGeoObjects:   true,
		CanDeleteGeoObjects: true,
		CanViewAll:          true,
		CanViewAllVersions:  true,
		IsAdmin:             true,
	}
}

// GrantsMapVisibility reports whether p makes every map visible regardless of
// its settings or grants: every flag implies view.
func (p Permissions) GrantsMapVisibility() bool {
	return p.IsAdmin || p.CanEdit || p.CanDelete || p.CanEditGeoObjects || p.CanDeleteGeoObjects || p.CanViewAll || p.CanViewAllVersions
}

// GrantsAllVersions holds for admins and anyone who can modify maps or geo
// objects, who act on other versions anyway. CanViewAll only covers the current
// version.
func (p Permissions) GrantsAllVersions() bool {
	return p.IsAdmin || p.CanEdit || p.CanDelete || p.CanEditGeoObjects || p.CanDeleteGeoObjects || p.CanViewAllVersions
}
