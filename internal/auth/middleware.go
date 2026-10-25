package auth

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tileserve-go/internal/auth/jwt"
)

// AccessTokenAuthenticator authenticates bearer tokens issued by an
// external identity provider (see oidc.AccessTokenAuthenticator). handled
// is false for a token it doesn't recognize as its own, which then falls
// through to jwt.ParseBearerToken; err is non-nil for a token it does
// recognize but rejects.
type AccessTokenAuthenticator interface {
	AuthenticateAccessToken(ctx context.Context, raw string) (username string, handled bool, err error)
}

// Middleware authenticates the request's bearer token against verifier and
// stores the resolved username and API-key id in the context for next. A
// missing token is rejected with 401 if requireToken is set and passes
// anonymously otherwise; an invalid token is always rejected. accessTokens, if
// non-nil, is tried first, so an OIDC provider's access tokens work as bearer
// tokens.
func Middleware(verifier jwt.Verifier, accessTokens AccessTokenAuthenticator, next http.Handler, requireToken bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if accessTokens != nil && serveAccessToken(w, r, accessTokens, next) {
			return
		}

		username, apiKeyID, hadToken, valid := jwt.ParseBearerToken(verifier, r)
		if requireToken && !hadToken {
			http.Error(w, "missing bearer token", http.StatusUnauthorized)
			return
		}

		if hadToken && !valid {
			logRejectedToken(r)
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)

			return
		}

		ctx := ContextWithUsername(r.Context(), username)
		if apiKeyID != uuid.Nil {
			ctx = ContextWithAPIKeyID(ctx, apiKeyID)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// serveAccessToken hands r's bearer token to accessTokens and, if it
// handles the token, either rejects the request or serves next as the
// authenticated user, reporting true either way. It reports false (having
// written nothing) for a token accessTokens doesn't handle, or none at all.
func serveAccessToken(w http.ResponseWriter, r *http.Request, accessTokens AccessTokenAuthenticator, next http.Handler) bool {
	raw := jwt.BearerTokenFromRequest(r)
	if raw == "" {
		return false
	}

	username, handled, err := accessTokens.AuthenticateAccessToken(r.Context(), raw)
	if !handled {
		return false
	}

	if err != nil {
		slog.WarnContext(r.Context(), "rejected oidc access token", "error", err)
		http.Error(w, "invalid or expired token", http.StatusUnauthorized)

		return true
	}

	next.ServeHTTP(w, r.WithContext(ContextWithUsername(r.Context(), username)))

	return true
}

// logRejectedToken warns of a rejected API-key JWT, naming the key it claims.
// A rejected login JWT is usually one that expired, which clients handle by
// refreshing, so it is only logged at debug level.
func logRejectedToken(r *http.Request) {
	if keyID := jwt.UnverifiedKeyID(jwt.BearerTokenFromRequest(r)); keyID != "" {
		slog.WarnContext(r.Context(), "rejected api key token", "api_key_id", keyID)
		return
	}

	slog.DebugContext(r.Context(), "rejected login token")
}
