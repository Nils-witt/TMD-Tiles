package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"nilswitt.dev/tileserve-go/internal/store"
)

// MCPTokenResolver resolves an MCP token (see store.CreateMCPToken) to who it
// authenticates as and what it may do, returning store.ErrInvalidMCPToken
// for one that is unknown, revoked or expired.
type MCPTokenResolver interface {
	ResolveMCPToken(ctx context.Context, token string) (store.ResolvedMCPToken, error)
}

// MCPTokenMiddleware authenticates a request by its MCP token
// (store.MCPTokenPrefix) and serves next with the token in the context (see
// MCPTokenFromContext). Any other request is refused with a 401: login,
// API-key and OIDC tokens carry none of the grants an MCP request is
// limited to, so they don't work here.
//
// Only the /mcp route is wrapped in this, which is what keeps MCP tokens
// separate: on every other route Middleware sees a non-JWT and rejects it.
// So a leaked MCP token, long-lived by design, exposes only the MCP tools
// its grants allow, never the rest of the REST API or the token management
// endpoints.
//
// Unlike Middleware, the token is only taken from the Authorization header,
// never from a ?token= query parameter, which would leave a long-lived
// secret in proxy and access logs.
func MCPTokenMiddleware(tokens MCPTokenResolver, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !strings.HasPrefix(raw, store.MCPTokenPrefix) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "an mcp token is required", http.StatusUnauthorized)

			return
		}

		token, err := tokens.ResolveMCPToken(r.Context(), raw)
		if errors.Is(err, store.ErrInvalidMCPToken) {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}

		if err != nil {
			http.Error(w, "failed to check token", http.StatusInternalServerError)
			return
		}

		next.ServeHTTP(w, r.WithContext(ContextWithMCPToken(r.Context(), token)))
	})
}
