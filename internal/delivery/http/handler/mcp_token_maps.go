package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-kit/tokens"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// MCPTokenScopes grants an MCP token one more scope (tmd-kit's
// mcptoken.Service).
type MCPTokenScopes interface {
	AddScope(ctx context.Context, id, scope string) error
}

// addCreatedMapToMCPToken lets an MCP token limited to a list of maps reach
// the map it just created or copied: without it, the token couldn't even
// read what it made. A failure is logged, not answered, since the map
// exists already.
func addCreatedMapToMCPToken(r *http.Request, st *postgres.Store, scopes MCPTokenScopes, mapID uuid.UUID) {
	token, ok := auth.MCPTokenFromContext(r.Context())
	if !ok || scopes == nil || slices.Contains(token.Scopes, domain.ScopeAllMaps) {
		return
	}

	scope := domain.MapScope(mapID)

	err := scopes.AddScope(r.Context(), token.ID, scope)

	switch {
	case err == nil:
		auditlog.Record(r, st, auditlog.MCPToken("update", token.ID, token.Username, "addedScope="+scope))
	case errors.Is(err, tokens.ErrNotFound):
		// Revoked or expired since the request was authenticated.
	case errors.Is(err, tokens.ErrInvalid):
		// The token lists as many maps as one may (kittokens.MaxMapScopes).
		slog.WarnContext(r.Context(), "mcp token can't reach the map it created", "map_id", mapID, "mcp_token_id", token.ID, "error", err)
	default:
		slog.ErrorContext(r.Context(), "failed to add created map to mcp token", "map_id", mapID, "mcp_token_id", token.ID, "error", err)
	}
}
