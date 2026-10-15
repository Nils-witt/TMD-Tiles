package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"nilswitt.dev/tileserve-go/internal/store"
)

// MCPTokenResolver resolves an MCP token (see store.CreateMCPToken) to the
// username it authenticates as, returning store.ErrInvalidMCPToken for one
// that is unknown, revoked or expired.
type MCPTokenResolver interface {
	ResolveMCPToken(ctx context.Context, token string) (string, error)
}

// MCPTokenMiddleware authenticates a request whose bearer token is an MCP
// token (store.MCPTokenPrefix) and serves next as that token's user; any
// other request is handed to otherwise unchanged, normally next behind the
// regular Middleware, so login, API-key and OIDC tokens keep working.
//
// Only the /mcp route is wrapped in this, which is what keeps MCP tokens
// separate: on every other route Middleware sees a non-JWT and rejects it.
// So a leaked MCP token, long-lived by design, exposes only read-only MCP
// tools, never the REST API or the token management endpoints.
//
// Unlike Middleware, the token is only taken from the Authorization header,
// never from a ?token= query parameter, which would leave a long-lived
// secret in proxy and access logs.
func MCPTokenMiddleware(tokens MCPTokenResolver, next, otherwise http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !strings.HasPrefix(raw, store.MCPTokenPrefix) {
			otherwise.ServeHTTP(w, r)
			return
		}

		username, err := tokens.ResolveMCPToken(r.Context(), raw)
		if errors.Is(err, store.ErrInvalidMCPToken) {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}

		if err != nil {
			http.Error(w, "failed to check token", http.StatusInternalServerError)
			return
		}

		next.ServeHTTP(w, r.WithContext(ContextWithUsername(r.Context(), username)))
	})
}
