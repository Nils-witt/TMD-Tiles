package access

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// Action is a change to a map or its contents. Each is allowed by one global
// permission flag or one per-map grant (see Policy.CanActOnMap), and the two
// aren't always the same flag.
type Action int

const (
	// ActionEditMap changes a map's settings or its version aliases: global
	// or per-map can_edit.
	ActionEditMap Action = iota + 1

	// ActionDeleteMap deletes a map: global or per-map can_delete.
	ActionDeleteMap

	// ActionUploadVersion uploads a version or changes a version's GeoJSON
	// layers: global can_create, or per-map can_edit. Global can_edit alone
	// doesn't allow it.
	ActionUploadVersion

	// ActionEditGeoObjects creates or changes geo objects and their groups:
	// global or per-map can_edit_geo_objects.
	ActionEditGeoObjects

	// ActionDeleteGeoObjects deletes geo objects and their groups: global or
	// per-map can_delete_geo_objects.
	ActionDeleteGeoObjects
)

func (a Action) allowedBy(perms domain.Permissions) bool {
	switch a {
	case ActionEditMap:
		return perms.CanEdit
	case ActionDeleteMap:
		return perms.CanDelete
	case ActionUploadVersion:
		return perms.CanCreate
	case ActionEditGeoObjects:
		return perms.CanEditGeoObjects
	case ActionDeleteGeoObjects:
		return perms.CanDeleteGeoObjects
	}

	return false
}

func (a Action) allowedOn(mp domain.MapPermission) bool {
	switch a {
	case ActionEditMap, ActionUploadVersion:
		return mp.CanEdit
	case ActionDeleteMap:
		return mp.CanDelete
	case ActionEditGeoObjects:
		return mp.CanEditGeoObjects
	case ActionDeleteGeoObjects:
		return mp.CanDeleteGeoObjects
	}

	return false
}

// Policy answers permission questions without writing responses: turning a
// refusal into a 403, or a failed lookup into a 500, is the caller's job.
type Policy struct {
	st Store
}

// New returns the Policy that reads from st.
func New(st Store) Policy {
	return Policy{st: st}
}

// ScopeAllowsMap reports whether p's credential may reach mapID at all: an
// API key must have mapID in its scope, an MCP token in its map list. A
// user's own access token always passes, since scoping only ever restricts a
// delegated credential's own access, never the user's.
func (pol Policy) ScopeAllowsMap(ctx context.Context, p Principal, mapID uuid.UUID) (bool, error) {
	if !p.tokenAllowsMap(mapID) {
		return false, nil
	}

	if !p.APIKeyID.Valid {
		return true, nil
	}

	return pol.st.APIKeyCanAccessMap(ctx, p.APIKeyID.UUID, mapID)
}

// ScopeAllowsVersion reports whether p's credential may reach version of
// mapID. See ScopeAllowsMap; an MCP token's map list covers every version of
// a listed map, while an API key's scope may list versions.
func (pol Policy) ScopeAllowsVersion(ctx context.Context, p Principal, mapID uuid.UUID, version string) (bool, error) {
	if !p.tokenAllowsMap(mapID) {
		return false, nil
	}

	if !p.APIKeyID.Valid {
		return true, nil
	}

	return pol.st.APIKeyCanAccessMapVersion(ctx, p.APIKeyID.UUID, mapID, version)
}

// FilterMapsByScope narrows maps to those p's credential may reach (see
// ScopeAllowsMap), reusing maps' backing array. A user's own access token
// keeps them all.
func (pol Policy) FilterMapsByScope(ctx context.Context, p Principal, maps []domain.MapRecord) ([]domain.MapRecord, error) {
	if p.MCPGrants != nil {
		maps = slices.DeleteFunc(maps, func(m domain.MapRecord) bool { return !p.MCPGrants.MapAllowed(m.UUID) })
	}

	if !p.APIKeyID.Valid {
		return maps, nil
	}

	filtered := make([]domain.MapRecord, 0, len(maps))

	for _, m := range maps {
		allowed, err := pol.st.APIKeyCanAccessMap(ctx, p.APIKeyID.UUID, m.UUID)
		if err != nil {
			return nil, err
		}

		if allowed {
			filtered = append(filtered, m)
		}
	}

	return filtered, nil
}

// CanActOnMap reports whether p may perform act on mapID: it passes if p's
// global permissions allow it (admins always pass), if p owns the map (an
// owner can do everything with it), or failing both, if p holds a per-map
// grant that allows it. A per-map grant only ever adds capability on top of
// the global flags, never removes it. Whatever that outcome, p's credential
// must also reach mapID (see ScopeAllowsMap). A map that doesn't exist is
// simply not owned, which leaves reporting it missing to the store operation
// the caller goes on to run.
func (pol Policy) CanActOnMap(ctx context.Context, p Principal, mapID uuid.UUID, act Action) (bool, error) {
	perms, err := pol.st.GetPermissions(ctx, p.Username)
	if err != nil {
		return false, err
	}

	if !perms.IsAdmin && !act.allowedBy(perms) {
		allowed, err := pol.ownerOrGranted(ctx, mapID, p.Username, act)
		if err != nil || !allowed {
			return false, err
		}
	}

	return pol.ScopeAllowsMap(ctx, p, mapID)
}

// MapAccess reports everything p may do with m, by the same rules as
// CanActOnMap and CanAdminMap, so a client can offer only what they allow.
// It looks up p's per-map grant only when the global permissions leave an
// action open, which keeps it cheap for a list of maps.
func (pol Policy) MapAccess(ctx context.Context, p Principal, m domain.MapRecord) (domain.MapAccess, error) {
	reachable, err := pol.ScopeAllowsMap(ctx, p, m.UUID)
	if err != nil || !reachable {
		return domain.MapAccess{}, err
	}

	perms, err := pol.st.GetPermissions(ctx, p.Username)
	if err != nil {
		return domain.MapAccess{}, err
	}

	if perms.IsAdmin || m.Owner == p.Username {
		return domain.FullMapAccess(), nil
	}

	acts := []Action{ActionEditMap, ActionDeleteMap, ActionUploadVersion, ActionEditGeoObjects, ActionDeleteGeoObjects}
	allowed := make(map[Action]bool, len(acts))
	needGrant := false

	for _, act := range acts {
		allowed[act] = act.allowedBy(perms)
		needGrant = needGrant || !allowed[act]
	}

	if needGrant {
		mp, err := pol.st.GetMapPermission(ctx, m.UUID, p.Username)
		if err != nil {
			return domain.MapAccess{}, err
		}

		for _, act := range acts {
			allowed[act] = allowed[act] || act.allowedOn(mp)
		}
	}

	return domain.MapAccess{
		CanEdit:             allowed[ActionEditMap],
		CanDelete:           allowed[ActionDeleteMap],
		CanUploadVersion:    allowed[ActionUploadVersion],
		CanEditGeoObjects:   allowed[ActionEditGeoObjects],
		CanDeleteGeoObjects: allowed[ActionDeleteGeoObjects],
	}, nil
}

func (pol Policy) ownerOrGranted(ctx context.Context, mapID uuid.UUID, username string, act Action) (bool, error) {
	owner, err := pol.isMapOwner(ctx, mapID, username)
	if err != nil || owner {
		return owner, err
	}

	mp, err := pol.st.GetMapPermission(ctx, mapID, username)
	if err != nil {
		return false, err
	}

	return act.allowedOn(mp), nil
}

// CanAdminMap reports whether p may manage who can access mapID and transfer
// its ownership: global admins and the map's owner may. p's credential must
// also reach mapID, even an admin's, so a scope that keeps a credential away
// from a map also keeps it from handing out access to it.
func (pol Policy) CanAdminMap(ctx context.Context, p Principal, mapID uuid.UUID) (bool, error) {
	// ScopeAllowsMap checks this too, but here it also spares the lookups.
	if !p.tokenAllowsMap(mapID) {
		return false, nil
	}

	perms, err := pol.st.GetPermissions(ctx, p.Username)
	if err != nil {
		return false, err
	}

	if !perms.IsAdmin {
		owner, err := pol.isMapOwner(ctx, mapID, p.Username)
		if err != nil || !owner {
			return false, err
		}
	}

	return pol.ScopeAllowsMap(ctx, p, mapID)
}

// isMapOwner reports false, not an error, for a map that doesn't exist.
// Ownership can be transferred, so the owner isn't always the creator.
func (pol Policy) isMapOwner(ctx context.Context, mapID uuid.UUID, username string) (bool, error) {
	m, err := pol.st.GetMap(ctx, mapID)
	if errors.Is(err, domain.ErrMapNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return m.Owner == username, nil
}

// CanViewMap reports whether p may see m: p's user may (see UserCanViewMap)
// and p's credential reaches m (see ScopeAllowsMap).
func (pol Policy) CanViewMap(ctx context.Context, p Principal, m domain.MapRecord) (bool, error) {
	visible, err := pol.UserCanViewMap(ctx, p.Username, m)
	if err != nil || !visible {
		return false, err
	}

	return pol.ScopeAllowsMap(ctx, p, m.UUID)
}

// UserCanViewMap reports whether username may see m, regardless of the
// scope of the credential they authenticated with. Maps are private by
// default: a user can see one because it's visible to everyone, because they
// own it, because their global permissions grant visibility of every map
// (see domain.Permissions.GrantsMapVisibility), or because they hold any
// per-map grant on it (see domain.MapPermission.GrantsVisibility).
func (pol Policy) UserCanViewMap(ctx context.Context, username string, m domain.MapRecord) (bool, error) {
	if m.VisibleToAll || m.Owner == username {
		return true, nil
	}

	perms, err := pol.st.GetPermissions(ctx, username)
	if err != nil {
		return false, err
	}

	if perms.GrantsMapVisibility() {
		return true, nil
	}

	mp, err := pol.st.GetMapPermission(ctx, m.UUID, username)
	if err != nil {
		return false, err
	}

	return mp.GrantsVisibility(), nil
}

// UserCanViewMapID is UserCanViewMap for the map id, false for a map that
// doesn't exist.
func (pol Policy) UserCanViewMapID(ctx context.Context, username string, id uuid.UUID) (bool, error) {
	m, err := pol.st.GetMap(ctx, id)
	if errors.Is(err, domain.ErrMapNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return pol.UserCanViewMap(ctx, username, m)
}

// CanViewAllVersions reports whether p may see every version of mapID rather
// than just its current one: the map's owner may, and so may anyone whose
// global permissions or per-map grant cover all versions (see
// domain.Permissions.GrantsAllVersions and
// domain.MapPermission.GrantsAllVersions). Everyone else who can see the map,
// anonymous callers included, only gets the current version. p's
// credential's version scope isn't consulted (see ScopeAllowsVersion).
func (pol Policy) CanViewAllVersions(ctx context.Context, p Principal, mapID uuid.UUID) (bool, error) {
	if p.Username == "" {
		return false, nil
	}

	owner, err := pol.isMapOwner(ctx, mapID, p.Username)
	if err != nil || owner {
		return owner, err
	}

	perms, err := pol.st.GetPermissions(ctx, p.Username)
	if err != nil {
		return false, err
	}

	if perms.GrantsAllVersions() {
		return true, nil
	}

	mp, err := pol.st.GetMapPermission(ctx, mapID, p.Username)
	if err != nil {
		return false, err
	}

	return mp.GrantsAllVersions(), nil
}

// CanViewVersion reports whether p may see version of mapID, given they may
// see the map: its current version is open to everyone who can, any other
// one only to those who may see all versions (see CanViewAllVersions). The
// current version costs a single cached lookup, which matters on the
// tile-serving path. It returns an error matching domain.ErrMapNotFound if
// mapID doesn't exist.
func (pol Policy) CanViewVersion(ctx context.Context, p Principal, mapID uuid.UUID, version string) (bool, error) {
	current, err := pol.st.GetCurrentVersion(ctx, mapID)
	if err != nil {
		return false, err
	}

	if version == current {
		return true, nil
	}

	return pol.CanViewAllVersions(ctx, p, mapID)
}

// ViewableVersions narrows versions of m, which p may see, to the ones p may
// see: all of them for someone who may see all versions, otherwise just m's
// current version, and in either case, if p's API key carries a version
// whitelist for m, only those (see postgres.Store.APIKeyScopedVersions). It
// reuses versions' backing array.
func (pol Policy) ViewableVersions(ctx context.Context, p Principal, m domain.MapRecord, versions []domain.MapVersionRecord) ([]domain.MapVersionRecord, error) {
	all, err := pol.CanViewAllVersions(ctx, p, m.UUID)
	if err != nil {
		return nil, fmt.Errorf("check version permissions: %w", err)
	}

	if !all {
		versions = slices.DeleteFunc(versions, func(v domain.MapVersionRecord) bool {
			return v.Version != m.CurrentVersion
		})
	}

	if !p.APIKeyID.Valid {
		return versions, nil
	}

	whitelist, restricted, err := pol.st.APIKeyScopedVersions(ctx, p.APIKeyID.UUID, m.UUID)
	if err != nil {
		return nil, fmt.Errorf("check api key version scope: %w", err)
	}

	if restricted {
		versions = slices.DeleteFunc(versions, func(v domain.MapVersionRecord) bool {
			return !slices.Contains(whitelist, v.Version)
		})
	}

	return versions, nil
}
