package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"nilswitt.dev/tmd-tiles/internal/auth/jwt"
	"nilswitt.dev/tmd-tiles/internal/store"
)

// APITokenResolver resolves an API token (see store.CreateAPIToken) to who it
// authenticates as, returning store.ErrInvalidAPIToken for one that is
// unknown, revoked or expired.
type APITokenResolver interface {
	ResolveAPIToken(ctx context.Context, token string) (store.ResolvedAPIToken, error)
}

// AccessToken is who a verified access token authenticates.
type AccessToken struct {
	Username string
	// ReadOnly is set for the tokens of a read-only issuer: they may only
	// read (see readOnlyAllowed).
	ReadOnly bool
}

// AccessTokenAuthenticator authenticates bearer tokens issued by an
// external identity provider (see oidc.AccessTokenAuthenticator). handled
// is false for a token it doesn't recognize as its own, which then falls
// through to jwt.ParseBearerToken; err is non-nil for a token it does
// recognize but rejects.
type AccessTokenAuthenticator interface {
	AuthenticateAccessToken(ctx context.Context, raw string) (token AccessToken, handled bool, err error)
}

// Middleware authenticates the request's bearer token and stores the
// resolved identity in the context for next. A missing token is rejected
// with 401 if requireToken is set and passes anonymously otherwise; an
// invalid token is always rejected. apiTokens, if non-nil, authenticates API
// tokens (store.APITokenPrefix); accessTokens, if non-nil, the identity
// provider's access tokens; what is left must be an API-key JWT verified by
// verifier.
func Middleware(verifier jwt.Verifier, apiTokens APITokenResolver, accessTokens AccessTokenAuthenticator, next http.Handler, requireToken bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if apiTokens != nil && serveAPIToken(w, r, apiTokens, next) {
			return
		}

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

		ctx := r.Context()
		if hadToken {
			ctx = ContextWithAPIKeyID(ContextWithUsername(ctx, username), apiKeyID)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// serveAPIToken authenticates r's bearer token if it is an API token and
// either rejects the request or serves next as the token's owner, reporting
// true either way. It reports false (having written nothing) for any other
// token, or none at all. Like other bearer tokens, an API token may come as
// ?token=, which map clients need to put it into tile URLs.
func serveAPIToken(w http.ResponseWriter, r *http.Request, apiTokens APITokenResolver, next http.Handler) bool {
	raw := jwt.BearerTokenFromRequest(r)
	if !strings.HasPrefix(raw, store.APITokenPrefix) {
		return false
	}

	token, err := apiTokens.ResolveAPIToken(r.Context(), raw)
	if errors.Is(err, store.ErrInvalidAPIToken) {
		slog.WarnContext(r.Context(), "rejected api token")
		http.Error(w, "invalid or expired token", http.StatusUnauthorized)

		return true
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "failed to resolve api token", "error", err)
		http.Error(w, "failed to check token", http.StatusInternalServerError)

		return true
	}

	next.ServeHTTP(w, r.WithContext(ContextWithAPIToken(r.Context(), token)))

	return true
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

	token, handled, err := accessTokens.AuthenticateAccessToken(r.Context(), raw)
	if !handled {
		return false
	}

	if err != nil {
		slog.WarnContext(r.Context(), "rejected oidc access token", "error", err)
		http.Error(w, "invalid or expired token", http.StatusUnauthorized)

		return true
	}

	if token.ReadOnly && !readOnlyAllowed(r) {
		http.Error(w, "a read-only token may only read", http.StatusForbidden)
		return true
	}

	ctx := ContextWithUsername(r.Context(), token.Username)
	if token.ReadOnly {
		ctx = context.WithValue(ctx, readOnlyContextKey, true)
	}

	next.ServeHTTP(w, r.WithContext(ctx))

	return true
}

// readOnlyAllowed reports whether a read-only token may make r: a GET or
// HEAD. Like API keys and API tokens it is a delegated credential, so it
// also stays off admin routes and token management (IsDelegatedCredential).
func readOnlyAllowed(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}

// logRejectedToken warns of a rejected API-key JWT, naming the key it claims.
func logRejectedToken(r *http.Request) {
	slog.WarnContext(r.Context(), "rejected bearer token", "api_key_id", jwt.UnverifiedKeyID(jwt.BearerTokenFromRequest(r)))
}
