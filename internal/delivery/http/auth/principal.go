package auth

import (
	"context"

	"nilswitt.dev/tmd-tiles/internal/usecase/access"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// PrincipalFromContext returns the access.Principal Middleware stored in
// ctx.
func PrincipalFromContext(ctx context.Context) access.Principal {
	p := access.Principal{Username: UsernameFromContext(ctx)}

	if id, ok := APIKeyIDFromContext(ctx); ok {
		p.APIKeyID = uuid.NullUUID{UUID: id, Valid: true}
	}

	if token, ok := MCPTokenFromContext(ctx); ok {
		g := domain.MCPGrantsOf(token.Scopes)
		p.MCPGrants = &g
	}

	if g, ok := ScreenGrantFromContext(ctx); ok {
		p.ScreenGrant = &g
	}

	return p
}
