package httputil

import (
	"net/http"
	"slices"
	"strings"
)

const (
	corsAllowMethods   = "GET, HEAD, POST, PUT, PATCH, DELETE"
	corsAllowHeaders   = "Authorization, Content-Type, Upload-Offset"
	corsExposeHeaders  = "Content-Disposition, Location, Upload-Offset, Upload-Length, Upload-Expires"
	corsMaxAgeSeconds  = "600"
	corsWildcardOrigin = "*"
)

// CORS allows exact origins or "*"; an empty allowedOrigins returns next
// unchanged. Paths at or below one of excludedPaths, matched by whole segments,
// bypass it, keeping same-origin endpoints such as login and the UI out of
// cross-origin reach.
//
// Access-Control-Allow-Credentials is never set: the API uses bearer tokens,
// and the only cookies (the OIDC flow) are used in top-level navigations CORS
// doesn't govern. Preflights are answered with 204 directly, since the
// method-scoped routes would reject OPTIONS with 405.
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

func pathExcluded(path string, excluded []string) bool {
	for _, prefix := range excluded {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}

	return false
}
