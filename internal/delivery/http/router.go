// Package http builds the HTTP route table on one Gin engine, each route in
// the auth guard it needs, behind CORS. It is the only package that knows
// every handler package, so they don't have to import each other to be wired
// together.
package http

import (
	"log/slog"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	kitauth "nilswitt.dev/tmd-kit/auth"
	"nilswitt.dev/tmd-kit/health"
	"nilswitt.dev/tmd-kit/instance"
	"nilswitt.dev/tmd-kit/proxyauth"
	"nilswitt.dev/tmd-kit/tokens/tokenhttp"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth/jwt"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/requestlog"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/addresssync"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/kittokens"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/sync"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

// corsExcludedPaths are only meant to be used same-origin, from the UI itself.
var corsExcludedPaths = []string{"/ui"}

// Deps is what the route table is built from.
type Deps struct {
	// Ready and Status serve tmd-kit's /ready and /api/status.
	Ready  *health.Readiness
	Status *health.Status
	Store  *postgres.Store
	// UIConfig is served at /ui-config.
	UIConfig handler.UIConfig
	// Logouts applies back-channel logouts (logout.Service).
	Logouts      handler.LogoutReceiver
	AccessTokens auth.AccessTokenAuthenticator
	// APITokens and MCPTokens authenticate tmd-kit's static tokens, which
	// Tokens issues on tmd-kit's token routes. Without Tokens.API those
	// routes are off.
	APITokens auth.APITokenAuthenticator
	MCPTokens auth.MCPTokenAuthenticator
	Tokens    kittokens.Services
	// TokenLimits limits the static tokens users issue.
	TokenLimits tokenhttp.Config
	// AuthFailures limits the credentials each client address can try; nil
	// does not.
	AuthFailures *kitauth.FailureLimiter
	// Screens authenticates the screens of Universam; nil accepts none.
	Screens auth.ScreenAuthenticator
	// AdminGroup is the groups claim value whose members manage service
	// accounts' tokens.
	AdminGroup string
	// Replica serves the change log to the read-only caches; nil without an
	// instance role.
	Replica http.Handler
	// ReadOnly makes this a read-only cache, which refuses every write.
	ReadOnly    bool
	SyncManager *sync.Manager
	// SyncAllowHTTP lets sync remotes be added with a plain http:// base URL.
	SyncAllowHTTP bool
	Hub           *events.Hub
	// AddressServer is nil when no address server is configured, which turns
	// off address search and the per-map address sync switch.
	AddressServer *addresssync.Client

	SPA http.Handler

	ServerUUID   uuid.UUID
	InstanceName string

	DataRoot     string
	KeysDir      string
	ArchivePerms tilearchive.ArchivePerms
	// MaxUploadBytes caps an uploaded tile archive; 0 refuses every upload.
	MaxUploadBytes int64

	AnonymousTileAccess handler.AnonymousTileAccess

	// TrustedProxies decide the client IP the request log shows.
	TrustedProxies []*net.IPNet
	// Certificates tells which requests a client certificate authenticates
	// (see auth.ProxyAuth); its zero value accepts none.
	Certificates proxyauth.Authenticator
	// CertificateEmails takes a certificate's common name for an email
	// address, not a username.
	CertificateEmails bool

	// CORSAllowedOrigins may contain "*"; empty disables CORS.
	CORSAllowedOrigins []string
}

// New wraps the route table in CORS, security headers and request logging. It
// panics if a route conflicts with another; TestNew catches that before it
// ships.
func New(d Deps) http.Handler {
	var table http.Handler = newRouteTable(d)
	if d.ReadOnly {
		table = instance.RefuseWrites(table, nil)
	}

	cors := httputil.CORS(d.CORSAllowedOrigins, corsExcludedPaths, table)

	return requestlog.Middleware(slog.Default(), d.TrustedProxies, httputil.SecurityHeaders(cors))
}

// newRouteTable registers every route on a new engine. TestOpenAPICoversRoutes
// compares its routes with the OpenAPI spec.
func newRouteTable(d Deps) *gin.Engine {
	engine := newEngine()
	r := &routes{Deps: d, engine: engine, public: routeGroup{engine}}
	r.authed = routeGroup{engine.Group("", r.guardAuth())}
	r.socket = routeGroup{engine.Group("", r.guardWebSocket())}
	r.admin = routeGroup{r.authed.Group("", r.adminOnly())}

	health.Register(engine, d.Ready, d.Status)
	r.register()

	if d.Replica != nil {
		// It checks the signature of the requests itself.
		engine.GET(instance.Path+"/*path", gin.WrapH(d.Replica))
	}

	return engine
}

// routes is split across register* methods only to keep each within funlen.
// public, authed and admin register on the engine behind no guard, guardAuth,
// and guardAuth plus adminOnly; socket behind guardWebSocket.
type routes struct {
	Deps

	engine                *gin.Engine
	public, authed, admin routeGroup
	socket                routeGroup
}

// tokenVerifier requires API-key JWTs to name this server as their audience.
func (r *routes) tokenVerifier() jwt.Verifier {
	return jwt.Verifier{Audience: r.ServerUUID.String(), Keys: r.Store}
}

// guardAuth requires a valid token or client certificate.
func (r *routes) guardAuth() gin.HandlerFunc {
	return r.AuthFailures.Wrap(fromMiddleware(func(next http.Handler) http.Handler {
		return r.authenticate(next, true)
	}))
}

// guardWebSocket is guardAuth for /ws, whose handler checks the Origin: only
// there does a certificate authenticate a WebSocket handshake.
func (r *routes) guardWebSocket() gin.HandlerFunc {
	return r.AuthFailures.Wrap(fromMiddleware(func(next http.Handler) http.Handler {
		proxy := r.proxyAuth()
		proxy.WebSocket = true

		return proxy.Middleware(next, r.authenticateToken(next, true))
	}))
}

// authenticate resolves the request's bearer token, a screen's included, or
// without one the client certificate a trusted proxy names.
func (r *routes) authenticate(next http.Handler, required bool) http.Handler {
	return r.proxyAuth().Middleware(next, auth.ScreenMiddleware(r.Screens, next, r.authenticateToken(next, required)))
}

func (r *routes) proxyAuth() auth.ProxyAuth {
	return auth.ProxyAuth{Certificates: r.Certificates, MatchEmail: r.CertificateEmails, Accounts: r.Store}
}

func (r *routes) authenticateToken(next http.Handler, required bool) http.Handler {
	return auth.Middleware(r.tokenVerifier(), r.APITokens, r.AccessTokens, next, required)
}

// adminOnly gates admin-only routes at registration rather than inside each
// handler. It runs after guardAuth.
func (r *routes) adminOnly() gin.HandlerFunc {
	return fromMiddleware(func(next http.Handler) http.Handler {
		return handler.AdminOnly(r.Store, next)
	})
}

// limitTiles limits the tokens tried on the tile files of the NoRoute
// fallback. The SPA's paths stay out of it: they take no token, so any would
// count as accepted.
func (r *routes) limitTiles() gin.HandlerFunc {
	limit := r.AuthFailures.Middleware()

	return func(c *gin.Context) {
		if _, ok := tilePathValues(c.Request.URL.EscapedPath()); ok {
			limit(c)
		}
	}
}

// checkAuth leaves the decision on anonymous access to the handler.
func (r *routes) checkAuth(h http.Handler) http.Handler {
	return r.authenticate(h, false)
}
