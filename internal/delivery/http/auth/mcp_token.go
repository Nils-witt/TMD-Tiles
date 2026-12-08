package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"nilswitt.dev/tmd-kit/tokens"
	"nilswitt.dev/tmd-kit/tokens/mcptoken"
)

// MCPTokenAuthenticator authenticates the MCP tokens of tmd-kit
// (kittokens.MCPTokens). Its errors wrap tokens.ErrUnauthenticated for a
// token that is unknown, revoked, expired, another service's or whose owner
// has no account.
type MCPTokenAuthenticator interface {
	// AuthenticateMCPToken returns the username of the token's owner, and
	// the token with the scopes its owner holds now.
	AuthenticateMCPToken(ctx context.Context, raw string) (string, mcptoken.Token, error)
}

// MCPTokenMiddleware authenticates a request by its MCP token
// ("tmd_tiles_mcp_…") and serves next with the token in the context (see
// MCPTokenFromContext). Any other request is refused with a 401: access
// tokens, API tokens and API-key JWTs carry none of the scopes an MCP
// request is limited to, so they don't work here.
//
// Only the /mcp route is wrapped in this, which is what keeps MCP tokens
// separate: on every other route Middleware refuses them. So a leaked MCP
// token, long-lived by design, exposes only the MCP tools its scopes allow,
// never the rest of the REST API or the token routes.
//
// Unlike Middleware, the token is only taken from the Authorization header,
// never from a ?token= query parameter, which would leave a long-lived
// secret in proxy and access logs.
func MCPTokenMiddleware(mcpTokens MCPTokenAuthenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := bearerFromHeader(r)
		if !ok || !tokens.IsToken(raw) || mcpTokens == nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "an mcp token is required", http.StatusUnauthorized)

			return
		}

		username, token, err := mcpTokens.AuthenticateMCPToken(r.Context(), raw)
		if errors.Is(err, tokens.ErrUnauthenticated) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)

			return
		}

		if err != nil {
			slog.ErrorContext(r.Context(), "failed to check mcp token", "error", err)
			http.Error(w, "failed to check token", http.StatusInternalServerError)

			return
		}

		next.ServeHTTP(w, r.WithContext(ContextWithMCPToken(r.Context(), username, token)))
	})
}
