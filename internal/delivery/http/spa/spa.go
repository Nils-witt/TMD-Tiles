// Package spa serves the embedded Vite single-page app, falling back to
// index.html for any path that isn't a file so the client-side router handles
// deep links and refreshes.
package spa

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// contentSecurityPolicy fits the built SPA, which loads every script, style
// sheet, worker and tile from its own origin and has no inline scripts.
// Emotion (MUI) and MapLibre set inline styles at runtime, hence
// 'unsafe-inline' for styles only. 'self' in connect-src also covers the /ws
// WebSocket; providerOrigins add the OpenID provider, whose discovery
// document and token endpoint the UI fetches to sign in and renew.
func contentSecurityPolicy(providerOrigins []string) string {
	connectSrc := strings.Join(append([]string{"'self'"}, providerOrigins...), " ")

	return "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; font-src 'self' data:; connect-src " + connectSrc + "; worker-src 'self' blob:; " +
		"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
}

// Origins returns the distinct origins (scheme://host[:port]) of urls, in
// order. Empty and unparsable URLs, those without a scheme or host, and hosts
// with characters that would end or split a CSP source are skipped.
func Origins(urls ...string) []string {
	var origins []string

	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" || strings.ContainsAny(u.Host, " ;,'\"") {
			continue
		}

		origin := u.Scheme + "://" + u.Host
		if !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}

	return origins
}

const (
	// Vite fingerprints everything under assets/, so a changed file gets a
	// new name.
	fingerprintedDir = "assets/"

	fingerprintedCacheControl = "public, max-age=31536000, immutable"

	// index.html names the current fingerprinted files, so it is revalidated
	// on every load.
	revalidateCacheControl = "no-cache"
)

// Handler serves the SPA in distFS's "dist" subdirectory. providerOrigins
// are the OpenID provider's origins (see Origins) the UI may connect to.
func Handler(distFS embed.FS, providerOrigins []string) (http.Handler, error) {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil, fmt.Errorf("sub dist: %w", err)
	}

	return handlerFS(sub, providerOrigins)
}

// handlerFS serves the SPA whose index.html is at sub's root.
func handlerFS(sub fs.FS, providerOrigins []string) (http.Handler, error) {
	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read dist/index.html: %w", err)
	}

	fileServer := http.FileServerFS(sub)
	csp := contentSecurityPolicy(providerOrigins)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)

		name := strings.TrimPrefix(r.URL.Path, "/")
		if fileExists(sub, name) {
			h.Set("Cache-Control", cacheControlFor(name))
			fileServer.ServeHTTP(w, r)

			return
		}

		h.Set("Cache-Control", revalidateCacheControl)
		h.Set("Content-Type", "text/html; charset=utf-8")

		_, _ = w.Write(index)
	}), nil
}

func fileExists(sub fs.FS, name string) bool {
	if name == "" {
		return false
	}

	info, err := fs.Stat(sub, name)
	if err != nil {
		return false
	}

	return !info.IsDir()
}

func cacheControlFor(name string) string {
	if strings.HasPrefix(name, fingerprintedDir) {
		return fingerprintedCacheControl
	}

	return revalidateCacheControl
}
