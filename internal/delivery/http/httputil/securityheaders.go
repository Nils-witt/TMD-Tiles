package httputil

import (
	"net/http"
	"strings"
)

const (
	// apiContentSecurityPolicy allows nothing, since API responses are data
	// and never meant to render as a page. The SPA handler sets its own.
	apiContentSecurityPolicy = "default-src 'none'; frame-ancestors 'none'"

	// strictTransportSecurity leaves out includeSubDomains, so it can't
	// affect other services under the same domain.
	strictTransportSecurity = "max-age=31536000"

	defaultCacheControl = "no-store"
)

// SecurityHeaders sets the security headers every response gets, before next
// runs, so a handler can replace any of them. The SPA sets its own
// Content-Security-Policy and caching, and tiles and layers set their own
// caching. Cache-Control defaults to no-store, since most responses carry
// tokens, keys or permission-checked data.
//
// Strict-Transport-Security is only sent over HTTPS, either direct or behind a
// TLS-terminating proxy that sets X-Forwarded-Proto. That header is believed
// from anyone: browsers ignore HSTS on plain HTTP responses, so forging it
// gains nothing.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", apiContentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", defaultCacheControl)

		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", strictTransportSecurity)
		}

		next.ServeHTTP(w, r)
	})
}
