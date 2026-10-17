// Package access decides what an authenticated caller may do with maps and
// their versions: see them, change them, or administer them. It is the one
// home of the permission model's rules (global flags, ownership, per-map and
// group grants, version visibility, and the narrower scope of an API key or
// MCP token), so that the REST handlers, the WebSocket event filter and the
// map copy all apply the same ones.
package access

import (
	"context"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/store"
)

// Store is the read side of the permission model that the rules consult.
// *store.Store implements it, with its lookups cached, which matters because
// several of them run on every tile request; package accesstest provides an
// in-memory one for tests.
type Store interface {
	GetMap(ctx context.Context, id uuid.UUID) (store.MapRecord, error)
	GetCurrentVersion(ctx context.Context, id uuid.UUID) (string, error)
	GetPermissions(ctx context.Context, username string) (store.Permissions, error)
	GetMapPermission(ctx context.Context, mapID uuid.UUID, username string) (store.MapPermission, error)
	APIKeyCanAccessMap(ctx context.Context, apiKeyID, mapID uuid.UUID) (bool, error)
	APIKeyCanAccessMapVersion(ctx context.Context, apiKeyID, mapID uuid.UUID, version string) (bool, error)
	APIKeyScopedVersions(ctx context.Context, apiKeyID, mapID uuid.UUID) (versions []string, restricted bool, err error)
}

var _ Store = (*store.Store)(nil)
