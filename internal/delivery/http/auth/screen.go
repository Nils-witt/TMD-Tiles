package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

const screenGrantContextKey contextKey = "screenGrant"

// ScreenAuthenticator authenticates the screens of Universam
// (screens.Authenticator). Its errors wrap domain.ErrScreenTokenRejected for a
// token it does not accept.
type ScreenAuthenticator interface {
	IsScreenToken(raw string) bool
	AuthenticateScreenToken(ctx context.Context, raw string) (string, domain.ScreenGrant, error)
}

// ScreenMiddleware serves authenticated for a request with a screen's token,
// as the user who sent the screen its map but limited to the maps of the
// token, and otherwise every other request. Nobody watches a screen, so it
// reaches only what drawing a map takes (screenRoute). The token is taken from
// the Authorization header only; a nil a accepts none.
func ScreenMiddleware(a ScreenAuthenticator, authenticated, otherwise http.Handler) http.Handler {
	if a == nil {
		return otherwise
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := bearerFromHeader(r)
		if !ok || !a.IsScreenToken(raw) {
			otherwise.ServeHTTP(w, r)
			return
		}

		username, grant, err := a.AuthenticateScreenToken(r.Context(), raw)
		if errors.Is(err, domain.ErrScreenTokenRejected) {
			slog.WarnContext(r.Context(), "rejected screen token", "error", err)
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)

			return
		}

		if err != nil {
			slog.ErrorContext(r.Context(), "failed to check screen token", "error", err)
			http.Error(w, "failed to check token", http.StatusServiceUnavailable)

			return
		}

		if !readOnlyAllowed(r) || !screenRoute(r.URL.EscapedPath()) {
			http.Error(w, "a screen may only read the maps it was sent", http.StatusForbidden)
			return
		}

		ctx := context.WithValue(ContextWithUsername(r.Context(), username), screenGrantContextKey, grant)
		authenticated.ServeHTTP(w, r.WithContext(ctx))
	})
}

// screenRoute reports whether path is the list of maps, or a version of one
// with its tiles, bounds, layers and geo objects. Whole archives and who may
// see a map are not for screens.
func screenRoute(path string) bool {
	if path == "/maps" {
		return true
	}

	rest, ok := strings.CutPrefix(path, "/maps/")
	if !ok {
		return false
	}

	s := strings.Split(rest, "/")
	if len(s) < 3 || s[1] != "version" {
		return false
	}

	return len(s) != 4 || (s[3] != "archive" && s[3] != "download")
}

// ScreenGrantFromContext returns what the screen that authenticated the
// request of ctx may read: present only on a request ScreenMiddleware
// authenticated.
func ScreenGrantFromContext(ctx context.Context) (domain.ScreenGrant, bool) {
	g, ok := ctx.Value(screenGrantContextKey).(domain.ScreenGrant)
	return g, ok
}
