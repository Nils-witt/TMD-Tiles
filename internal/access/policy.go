package access

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/store"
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

// allowedBy reports whether the global permissions perms allow a on every
// map. An unknown Action is never allowed.
func (a Action) allowedBy(perms store.Permissions) bool {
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

// allowedOn reports whether the per-map grant mp allows a on its map. An
// unknown Action is never allowed.
func (a Action) allowedOn(mp store.MapPermission) bool {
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

// Policy applies the permission model's rules, reading what they need from a
// Store. Its methods answer (allowed, err) and never write a response:
// turning a refusal into a 403, or a failed lookup into a 500, is the
// caller's job. Get one from New.
type Policy struct {
	st Store
}

// New returns the Policy that reads from st.
func New(st Store) Policy {
	return Policy{st: st}
}

// ScopeAllowsMap reports whether p's credential may reach mapID at all: an
// API key must have mapID in its scope, an MCP token in its map list. A
// login token always passes, since scoping only ever restricts a
// credential's own access, never a user's login session.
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
// ScopeAllowsMap), reusing maps' backing array. A login token keeps them
// all.
func (pol Policy) FilterMapsByScope(ctx context.Context, p Principal, maps []store.MapRecord) ([]store.MapRecord, error) {
	if p.MCPToken != nil {
		maps = slices.DeleteFunc(maps, func(m store.MapRecord) bool { return !p.MCPToken.Grants.MapAllowed(m.UUID) })
	}

	if !p.APIKeyID.Valid {
		return maps, nil
	}

	filtered := make([]store.MapRecord, 0, len(maps))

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

// ownerOrGranted reports whether username may perform act on mapID because
// they own it or, failing that, because their per-map grant allows it.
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

// CanAdminMap reports whether p may administer mapID: manage who else may
// access it and transfer its ownership. Global admins may, and so may the
// map's owner, since that is part of an owner being able to do everything
// with their map. Whatever that outcome, p's credential must also reach
// mapID (see ScopeAllowsMap), even an admin's: administering a map is the
// most a credential can do with it, so a scope that keeps a credential away
// from a map must keep it from handing out access to that map too.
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

// isMapOwner reports whether username owns mapID. A map's owner starts out
// as its creator but can be transferred, so this is not always who created
// it. A map that doesn't exist reports false rather than an error.
func (pol Policy) isMapOwner(ctx context.Context, mapID uuid.UUID, username string) (bool, error) {
	m, err := pol.st.GetMap(ctx, mapID)
	if errors.Is(err, store.ErrMapNotFound) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return m.Owner == username, nil
}

// CanViewMap reports whether p may see m: p's user may (see UserCanViewMap)
// and p's credential reaches m (see ScopeAllowsMap).
func (pol Policy) CanViewMap(ctx context.Context, p Principal, m store.MapRecord) (bool, error) {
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
// (see store.Permissions.GrantsMapVisibility), or because they hold any
// per-map grant on it (see store.MapPermission.GrantsVisibility).
func (pol Policy) UserCanViewMap(ctx context.Context, username string, m store.MapRecord) (bool, error) {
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

// CanViewAllVersions reports whether p may see every version of mapID rather
// than just its current one: the map's owner may, and so may anyone whose
// global permissions or per-map grant cover all versions (see
// store.Permissions.GrantsAllVersions and
// store.MapPermission.GrantsAllVersions). Everyone else who can see the map,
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
// tile-serving path. It returns an error matching store.ErrMapNotFound if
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
// whitelist for m, only those (see store.Store.APIKeyScopedVersions). It
// reuses versions' backing array.
func (pol Policy) ViewableVersions(ctx context.Context, p Principal, m store.MapRecord, versions []store.MapVersionRecord) ([]store.MapVersionRecord, error) {
	all, err := pol.CanViewAllVersions(ctx, p, m.UUID)
	if err != nil {
		return nil, fmt.Errorf("check version permissions: %w", err)
	}

	if !all {
		versions = slices.DeleteFunc(versions, func(v store.MapVersionRecord) bool {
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
		versions = slices.DeleteFunc(versions, func(v store.MapVersionRecord) bool {
			return !slices.Contains(whitelist, v.Version)
		})
	}

	return versions, nil
}
