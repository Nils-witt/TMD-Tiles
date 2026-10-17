package access

import (
	"context"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/store"
)

// Principal is who a request acts as: a user, plus the credential that
// authenticated the request when that credential carries a scope of its own.
// Such a scope only ever narrows what Username could otherwise do; a login
// token carries none.
type Principal struct {
	// Username is the acting user, or "" for an anonymous request.
	Username string

	// APIKeyID is set when an API key authenticated the request; its scope
	// lives in the Store (see Store.APIKeyCanAccessMap).
	APIKeyID uuid.NullUUID

	// MCPToken is set when an MCP token authenticated the request; its map
	// list travels with it (see store.MCPTokenGrants.MapAllowed).
	MCPToken *store.ResolvedMCPToken
}

// PrincipalFromContext returns the Principal the auth middleware stored in
// ctx.
func PrincipalFromContext(ctx context.Context) Principal {
	p := Principal{Username: auth.UsernameFromContext(ctx)}

	if id, ok := auth.APIKeyIDFromContext(ctx); ok {
		p.APIKeyID = uuid.NullUUID{UUID: id, Valid: true}
	}

	if token, ok := auth.MCPTokenFromContext(ctx); ok {
		p.MCPToken = &token
	}

	return p
}

// tokenAllowsMap reports whether p's MCP token, if any, lists mapID. It
// needs no lookup, so callers check it before anything that does.
func (p Principal) tokenAllowsMap(mapID uuid.UUID) bool {
	return p.MCPToken == nil || p.MCPToken.Grants.MapAllowed(mapID)
}
