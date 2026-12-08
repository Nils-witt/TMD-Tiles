package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// addCreatedMapToMCPToken lets an MCP token limited to a list of maps reach
// the map it just created or copied: without it, the token couldn't even
// read what it made. A failure is logged, not answered, since the map
// exists already.
func addCreatedMapToMCPToken(r *http.Request, st *postgres.Store, mapID uuid.UUID) {
	token, ok := auth.MCPTokenFromContext(r.Context())
	if !ok || slices.Contains(token.Scopes, domain.ScopeAllMaps) {
		return
	}

	scope := domain.MapScope(mapID)

	err := st.AddMCPTokenScope(r.Context(), token.ID, scope, domain.ScopeAllMaps)
	if errors.Is(err, domain.ErrMCPTokenNotFound) {
		return
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "failed to add created map to mcp token", "map_id", mapID, "mcp_token_id", token.ID, "error", err)
		return
	}

	auditlog.Record(r, st, auditlog.MCPToken("update", token.ID, token.Username, "addedScope="+scope))
}
