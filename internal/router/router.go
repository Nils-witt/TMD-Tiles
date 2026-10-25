// Package router builds tileserve-go's HTTP route table: every route on one
// stdlib http.ServeMux, each wrapped in the auth guard it needs, behind the
// CORS handling. It is the one package that knows about every handler
// package (webserver, auditlog, auth, oidc, mcpserver) and the sync manager,
// which keeps those packages from having to import each other just to be
// wired together.
package router

import (
	"net"
	"net/http"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/auth/oidc"
	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/sync"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
	"nilswitt.dev/tileserve-go/internal/webserver"
)

// corsExcludedPaths never get CORS headers, whatever CORSAllowedOrigins
// says: the login and token endpoints and the embedded UI are only meant to
// be used same-origin, from the UI itself.
var corsExcludedPaths = []string{"/login", "/refresh", "/auth/methods", "/ui"}

// Deps is everything the route table is built from: the services the
// handlers call and the part of the application config they read. OIDC and
// AccessTokens are nil when that kind of login or bearer token isn't
// configured.
type Deps struct {
	Store        *store.Store
	JWTSecret    []byte
	OIDC         *oidc.Authenticator
	AccessTokens auth.AccessTokenAuthenticator
	SyncManager  *sync.Manager
	Hub          *events.Hub

	// SPA serves the embedded frontend on the "/" catch-all.
	SPA http.Handler

	// ServerUUID and InstanceName identify this instance on /version.
	ServerUUID   uuid.UUID
	InstanceName string

	DataRoot     string
	KeysDir      string
	ArchivePerms tilearchive.ArchivePerms

	// AnonymousTileAccess decides who may fetch tile files without a token.
	AnonymousTileAccess webserver.AnonymousTileAccess

	// TrustedProxies are believed for the client IP the login rate limiter
	// keys on.
	TrustedProxies []*net.IPNet

	// CORSAllowedOrigins lists the origins (or "*") allowed to call the API
	// and open /ws cross-origin. Empty disables CORS.
	CORSAllowedOrigins []string
}

// New builds the full route table from d and wraps it in the CORS handling.
// http.ServeMux panics on conflicting patterns, so New panics if a route
// added here is ambiguous with another; TestNew catches that before it ships.
func New(d Deps) http.Handler {
	r := &routes{mux: http.NewServeMux(), Deps: d}
	r.register()

	return httputil.CORS(d.CORSAllowedOrigins, corsExcludedPaths, r.mux)
}

// routes carries the mux and the dependencies through the register*
// methods, which are split up only to keep each within funlen's limit.
type routes struct {
	Deps

	mux *http.ServeMux
}

// guardAuth requires a valid bearer token.
func (r *routes) guardAuth(h http.Handler) http.Handler {
	return auth.Middleware(r.JWTSecret, r.Store, r.AccessTokens, h, true)
}

// checkAuth resolves a bearer token if there is one but lets the request
// through without one, leaving the handler to decide on anonymous access.
func (r *routes) checkAuth(h http.Handler) http.Handler {
	return auth.Middleware(r.JWTSecret, r.Store, r.AccessTokens, h, false)
}

// guardAdmin requires a valid bearer token (guardAuth) AND the global
// is_admin permission, gating admin-only routes once, here, at registration
// time rather than inside each handler.
func (r *routes) guardAdmin(h http.Handler) http.Handler {
	return r.guardAuth(webserver.AdminOnly(r.Store, h))
}
