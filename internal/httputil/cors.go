package httputil

import (
	"net/http"
	"slices"
	"strings"
)

const (
	corsAllowMethods   = "GET, HEAD, POST, PUT, PATCH, DELETE"
	corsAllowHeaders   = "Authorization, Content-Type"
	corsExposeHeaders  = "Content-Disposition"
	corsMaxAgeSeconds  = "600"
	corsWildcardOrigin = "*"
)

// CORS wraps next with Cross-Origin Resource Sharing support for the given
// allowedOrigins: exact origins such as "https://app.example.com", or "*"
// to allow any origin. An empty list returns next unchanged, so CORS stays
// off unless explicitly configured.
//
// Requests whose path is one of excludedPaths, or lies below one (segment
// aware: "/login" covers "/login/oidc" but not "/loginfoo"), are passed to
// next untouched. That keeps endpoints meant for same-origin use only, such
// as login and the embedded UI, out of cross-origin reach.
//
// Access-Control-Allow-Credentials is never set: the API authenticates with
// bearer tokens in the Authorization header, which a cross-origin caller
// sends explicitly, and the only cookies (the OIDC login flow) are used in
// top-level navigations that CORS doesn't govern.
//
// A preflight from an allowed origin is answered directly with 204 rather
// than handed to next, since the method-scoped routes and RequireMethod
// would otherwise reject the OPTIONS request with 405.
func CORS(allowedOrigins, excludedPaths []string, next http.Handler) http.Handler {
	if len(allowedOrigins) == 0 {
		return next
	}

	wildcard := slices.Contains(allowedOrigins, corsWildcardOrigin)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if pathExcluded(r.URL.Path, excludedPaths) {
			next.ServeHTTP(w, r)
			return
		}

		// The response varies by Origin even when this one isn't allowed:
		// tile responses are publicly cacheable, and a shared cache must not
		// hand one origin's (header-less) response to another.
		w.Header().Add("Vary", "Origin")

		origin := r.Header.Get("Origin")
		if origin == "" || (!wildcard && !slices.Contains(allowedOrigins, origin)) {
			next.ServeHTTP(w, r)
			return
		}

		if wildcard {
			w.Header().Set("Access-Control-Allow-Origin", corsWildcardOrigin)
		} else {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}

		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			w.Header().Set("Access-Control-Allow-Methods", corsAllowMethods)
			w.Header().Set("Access-Control-Allow-Headers", corsAllowHeaders)
			w.Header().Set("Access-Control-Max-Age", corsMaxAgeSeconds)
			w.WriteHeader(http.StatusNoContent)

			return
		}

		w.Header().Set("Access-Control-Expose-Headers", corsExposeHeaders)
		next.ServeHTTP(w, r)
	})
}

// pathExcluded reports whether path equals one of excluded or lies below
// one of them, matching on whole path segments.
func pathExcluded(path string, excluded []string) bool {
	for _, prefix := range excluded {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}

	return false
}
