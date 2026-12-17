// Package accesstest provides an in-memory access.Store, so that the
// permission rules can be tested without Postgres.
package accesstest

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"
)

// MapUser keys a per-map grant.
type MapUser struct {
	MapID    uuid.UUID
	Username string
}

// Store is an in-memory access.Store whose lookups answer the way
// *postgres.Store's do: an unknown map is domain.ErrMapNotFound, an unknown user
// fails GetPermissions, a missing per-map grant is the zero value, and an API
// key with no scope may access everything. The zero value is a store with no
// maps and no users.
type Store struct {
	Maps map[uuid.UUID]domain.MapRecord

	Permissions map[string]domain.Permissions

	MapPermissions map[MapUser]domain.MapPermission

	// APIKeyScopes maps a scoped key to its maps and their version whitelists
	// (empty: every version). A key absent here is unscoped.
	APIKeyScopes map[uuid.UUID]map[uuid.UUID][]string

	// Err, when set, fails every lookup.
	Err error
}

var _ access.Store = (*Store)(nil)

// GetMap returns the map id, or domain.ErrMapNotFound.
func (s *Store) GetMap(_ context.Context, id uuid.UUID) (domain.MapRecord, error) {
	if s.Err != nil {
		return domain.MapRecord{}, s.Err
	}

	m, ok := s.Maps[id]
	if !ok {
		return domain.MapRecord{}, domain.ErrMapNotFound
	}

	return m, nil
}

// GetCurrentVersion returns the current version of map id, or
// domain.ErrMapNotFound.
func (s *Store) GetCurrentVersion(ctx context.Context, id uuid.UUID) (string, error) {
	m, err := s.GetMap(ctx, id)

	return m.CurrentVersion, err
}

// GetPermissions returns username's global permissions, failing for an
// unknown user as the real query does.
func (s *Store) GetPermissions(_ context.Context, username string) (domain.Permissions, error) {
	if s.Err != nil {
		return domain.Permissions{}, s.Err
	}

	p, ok := s.Permissions[username]
	if !ok {
		return domain.Permissions{}, fmt.Errorf("get permissions for %q: no such user", username)
	}

	return p.Effective(), nil
}

// GetMapPermission returns username's grant on mapID, or the zero value.
func (s *Store) GetMapPermission(_ context.Context, mapID uuid.UUID, username string) (domain.MapPermission, error) {
	if s.Err != nil {
		return domain.MapPermission{}, s.Err
	}

	return s.MapPermissions[MapUser{MapID: mapID, Username: username}], nil
}

// APIKeyCanAccessMap reports whether apiKeyID is unscoped or has mapID in
// its scope.
func (s *Store) APIKeyCanAccessMap(_ context.Context, apiKeyID, mapID uuid.UUID) (bool, error) {
	if s.Err != nil {
		return false, s.Err
	}

	scope, scoped := s.APIKeyScopes[apiKeyID]
	if !scoped {
		return true, nil
	}

	_, inScope := scope[mapID]

	return inScope, nil
}

// APIKeyCanAccessMapVersion reports whether apiKeyID may access version of
// mapID: unscoped, or mapID in scope with no version whitelist or version
// in it.
func (s *Store) APIKeyCanAccessMapVersion(_ context.Context, apiKeyID, mapID uuid.UUID, version string) (bool, error) {
	if s.Err != nil {
		return false, s.Err
	}

	scope, scoped := s.APIKeyScopes[apiKeyID]
	if !scoped {
		return true, nil
	}

	versions, inScope := scope[mapID]
	if !inScope {
		return false, nil
	}

	return len(versions) == 0 || slices.Contains(versions, version), nil
}

// APIKeyScopedVersions returns apiKeyID's version whitelist for mapID, with
// restricted false when every version should be shown.
func (s *Store) APIKeyScopedVersions(_ context.Context, apiKeyID, mapID uuid.UUID) (versions []string, restricted bool, err error) {
	if s.Err != nil {
		return nil, false, s.Err
	}

	versions = s.APIKeyScopes[apiKeyID][mapID]
	if len(versions) == 0 {
		return nil, false, nil
	}

	return versions, true, nil
}
