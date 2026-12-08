// Package access holds the permission rules for maps and their versions, so the
// REST handlers, the WebSocket event filter and the map copy all apply the same
// ones.
package access

import (
	"context"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// Store is the read side of the permission model. *postgres.Store implements it
// with cached lookups, since several run on every tile request.
type Store interface {
	GetMap(ctx context.Context, id uuid.UUID) (domain.MapRecord, error)
	GetCurrentVersion(ctx context.Context, id uuid.UUID) (string, error)
	GetPermissions(ctx context.Context, username string) (domain.Permissions, error)
	GetMapPermission(ctx context.Context, mapID uuid.UUID, username string) (domain.MapPermission, error)
	APIKeyCanAccessMap(ctx context.Context, apiKeyID, mapID uuid.UUID) (bool, error)
	APIKeyCanAccessMapVersion(ctx context.Context, apiKeyID, mapID uuid.UUID, version string) (bool, error)
	APIKeyScopedVersions(ctx context.Context, apiKeyID, mapID uuid.UUID) (versions []string, restricted bool, err error)
}

var _ Store = (*postgres.Store)(nil)
