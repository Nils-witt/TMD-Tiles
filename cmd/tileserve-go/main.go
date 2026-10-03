// Command tileserve-go serves versioned map tile pyramids and geo objects
// over HTTP, backed by PostgreSQL and protected by JWT-based authentication.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/frontend"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/auth/ldap"
	"nilswitt.dev/tileserve-go/internal/auth/oidc"
	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/serverid"
	"nilswitt.dev/tileserve-go/internal/serverkey"
	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/sync"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
	"nilswitt.dev/tileserve-go/internal/webserver"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"
	"nilswitt.dev/tileserve-go/internal/webserver/spa"
)

type ApplicationConfig struct {
	DataRoot string
	KeysDir  string

	JWTSecret string

	DBDSN string

	SeedUsername string
	SeedPassword string

	Port string

	// InstanceName is an optional human-readable name for this instance,
	// shown in the startup log, /version and the UI.
	InstanceName string

	// AnonymousDisabled, when true, disables anonymous tile access
	// server-wide, overriding any individual map's AnonymousAllowed flag.
	AnonymousDisabled bool

	// AnonymousAllowedSubnets, when non-empty, restricts anonymous tile
	// access to clients whose IP falls within one of these subnets. An
	// empty list means unrestricted.
	AnonymousAllowedSubnets []*net.IPNet

	// CORSAllowedOrigins lists the origins (or "*") allowed to call the API
	// cross-origin. Empty disables CORS entirely, leaving browsers to block
	// cross-origin requests as before.
	CORSAllowedOrigins []string

	OIDC auth.ApplicationOIDCConfig

	LDAP auth.ApplicationLDAPConfig
}

// corsExcludedPaths never get CORS headers, whatever CORSAllowedOrigins
// says: the login and token endpoints and the embedded UI are only meant to
// be used same-origin, from the UI itself.
var corsExcludedPaths = []string{"/login", "/refresh", "/auth/methods", "/ui"}

// envOrDefault returns the value of the environment variable key, or
// fallback if it is unset or empty.
func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}

// envBool returns whether the environment variable key is set to "true",
// for the common case of a boolean flag whose default comes from an env var.
func envBool(key string) bool {
	return os.Getenv(key) == "true"
}

// splitList splits a comma-separated list, trimming whitespace around each
// entry and skipping blank ones. An empty or all-blank raw value returns a
// nil slice.
func splitList(raw string) []string {
	var values []string

	for entry := range strings.SplitSeq(raw, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			values = append(values, entry)
		}
	}

	return values
}

// parseSubnets parses a comma-separated list of CIDR subnets (e.g.
// "10.0.0.0/8,192.168.1.0/24") into their parsed form, skipping blank
// entries. An empty or all-blank raw value returns a nil slice.
func parseSubnets(raw string) ([]*net.IPNet, error) {
	var subnets []*net.IPNet

	for entry := range strings.SplitSeq(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		_, subnet, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("anonymous-allowed-subnets: invalid CIDR %q: %w", entry, err)
		}

		subnets = append(subnets, subnet)
	}

	return subnets, nil
}

// main parses configuration (flags/env), connects to and migrates the
// database, optionally seeds an initial user, then wires up and starts the
// HTTP server. See the mux.Handle calls below for the route table.
func main() {
	if len(os.Args) > 1 && os.Args[1] == "status" {
		statusCmd(os.Args[2:])
		return
	}

	dataRoot := flag.String("data-root", envOrDefault("DATA_ROOT", "./data/overlays"), "directory to serve files from (env DATA_ROOT)")
	keysDir := flag.String("keys-dir", envOrDefault("KEYS_DIR", "./data/keys"), "directory for storing key pairs (env KEYS_DIR)")
	jwtSecret := flag.String("jwt-secret", envOrDefault("JWT_SECRET", ""), "secret used to sign and verify JWTs (env JWT_SECRET)")
	dbDSN := flag.String("db-dsn", envOrDefault("DATABASE_URL", "postgres://user:pass@localhost:5432/db"), "postgres connection string, e.g. postgres://user:pass@host:5432/db (env DATABASE_URL)")
	seedUsername := flag.String("seed-username", envOrDefault("SEED_USERNAME", "admin"), "username to create on startup if it doesn't already exist (env SEED_USERNAME)")
	seedPassword := flag.String("seed-password", envOrDefault("SEED_PASSWORD", "admin"), "password for -seed-username (env SEED_PASSWORD)")
	port := flag.String("port", envOrDefault("PORT", "80"), "port to listen on (env PORT)")
	instanceName := flag.String("instance-name", envOrDefault("INSTANCE_NAME", ""), "human-readable name of this instance, shown in the UI and /version (env INSTANCE_NAME)")
	anonymousDisabled := flag.Bool("anonymous-disabled", envBool("ANONYMOUS_DISABLED"), "disable anonymous tile access server-wide, overriding any map's anonymousAllowed setting (env ANONYMOUS_DISABLED)")
	anonymousAllowedSubnets := flag.String("anonymous-allowed-subnets", envOrDefault("ANONYMOUS_ALLOWED_SUBNETS", ""), "comma-separated CIDR subnets allowed to use anonymous tile access when enabled, e.g. 10.0.0.0/8,192.168.1.0/24; empty means unrestricted (env ANONYMOUS_ALLOWED_SUBNETS)")
	corsAllowedOrigins := flag.String("cors-allowed-origins", envOrDefault("CORS_ALLOWED_ORIGINS", ""), "comma-separated origins allowed to call the API and open the /ws WebSocket cross-origin, e.g. https://app.example.com, or * for any; empty disables CORS; /login, /refresh, /auth/methods and /ui never get CORS headers (env CORS_ALLOWED_ORIGINS)")
	oidcIssuerURL := flag.String("oidc-issuer-url", envOrDefault("OIDC_ISSUER_URL", ""), "OpenID Connect issuer URL; set together with -oidc-client-id, -oidc-client-secret and -oidc-redirect-url to enable SSO login (env OIDC_ISSUER_URL)")
	oidcClientID := flag.String("oidc-client-id", envOrDefault("OIDC_CLIENT_ID", ""), "OpenID Connect client id (env OIDC_CLIENT_ID)")
	oidcClientSecret := flag.String("oidc-client-secret", envOrDefault("OIDC_CLIENT_SECRET", ""), "OpenID Connect client secret (env OIDC_CLIENT_SECRET)")
	oidcRedirectURL := flag.String("oidc-redirect-url", envOrDefault("OIDC_REDIRECT_URL", ""), "OpenID Connect redirect URL, must exactly match what's registered with the provider, e.g. https://tiles.example.com/login/oidc/callback (env OIDC_REDIRECT_URL)")
	oidcAccessTokenAudience := flag.String("oidc-access-token-audience", envOrDefault("OIDC_ACCESS_TOKEN_AUDIENCE", ""), "comma-separated audiences; if set, also accept JWT access tokens from the OpenID Connect login provider and -oidc-access-token-issuers directly as API bearer tokens, provided their aud claim contains at least one of these values (often the client id or a dedicated API audience) (env OIDC_ACCESS_TOKEN_AUDIENCE)")
	oidcAccessTokenIssuers := flag.String("oidc-access-token-issuers", envOrDefault("OIDC_ACCESS_TOKEN_ISSUERS", ""), "comma-separated issuer URLs whose JWT access tokens are accepted as API bearer tokens in addition to -oidc-issuer-url's; each is discovered via its /.well-known/openid-configuration; requires -oidc-access-token-audience, but not OpenID Connect login (env OIDC_ACCESS_TOKEN_ISSUERS)")
	oidcAdminGroup := flag.String("oidc-admin-group", envOrDefault("OIDC_ADMIN_GROUP", ""), "groups claim value whose members are admins: the group linked to it is given admin on every startup, and membership follows the claim at each login (env OIDC_ADMIN_GROUP)")
	ldapURL := flag.String("ldap-url", envOrDefault("LDAP_URL", ""), "LDAP server URL, e.g. ldaps://ldap.example.com:636; set together with -ldap-base-dn and -ldap-user-filter to let /login fall back to LDAP bind authentication for accounts not known locally (env LDAP_URL)")
	ldapBindDN := flag.String("ldap-bind-dn", envOrDefault("LDAP_BIND_DN", ""), "DN of the service account used to search for a user's entry; leave unset to search anonymously (env LDAP_BIND_DN)")
	ldapBindPassword := flag.String("ldap-bind-password", envOrDefault("LDAP_BIND_PASSWORD", ""), "password for -ldap-bind-dn (env LDAP_BIND_PASSWORD)")
	ldapBaseDN := flag.String("ldap-base-dn", envOrDefault("LDAP_BASE_DN", ""), "search base for resolving a username to a directory entry, e.g. ou=people,dc=example,dc=com (env LDAP_BASE_DN)")
	ldapUserFilter := flag.String("ldap-user-filter", envOrDefault("LDAP_USER_FILTER", "(uid=%s)"), `LDAP filter used to find a user's entry below -ldap-base-dn, with a "%s" placeholder for the username, e.g. (sAMAccountName=%s) for Active Directory (env LDAP_USER_FILTER)`)
	ldapStartTLS := flag.Bool("ldap-start-tls", envBool("LDAP_START_TLS"), "upgrade a plain ldap:// connection with StartTLS before binding; ignored for an ldaps:// URL (env LDAP_START_TLS)")
	ldapInsecureSkipVerify := flag.Bool("ldap-insecure-skip-verify", envBool("LDAP_INSECURE_SKIP_VERIFY"), "skip verification of the LDAP server's TLS certificate, for ldaps:// or -ldap-start-tls; insecure, only use if the certificate can't otherwise be trusted (env LDAP_INSECURE_SKIP_VERIFY)")
	ldapCACertFile := flag.String("ldap-ca-cert-file", envOrDefault("LDAP_CA_CERT_FILE", ""), "path to a PEM-encoded CA certificate (or bundle) used to verify the LDAP server's TLS certificate, for ldaps:// or -ldap-start-tls, instead of the system trust store; ignored if -ldap-insecure-skip-verify is set (env LDAP_CA_CERT_FILE)")
	ldapDebug := flag.Bool("ldap-debug", envBool("LDAP_DEBUG"), "log each step of LDAP authentication (bind/search attempts, resolved DN, success/failure), including the username of every login attempt; off by default since that's per-attempt log volume (env LDAP_DEBUG)")

	flag.Parse()

	subnets, err := parseSubnets(*anonymousAllowedSubnets)
	if err != nil {
		log.Fatal(err)
	}

	config := ApplicationConfig{
		DataRoot:                *dataRoot,
		KeysDir:                 *keysDir,
		DBDSN:                   *dbDSN,
		SeedUsername:            *seedUsername,
		SeedPassword:            *seedPassword,
		Port:                    *port,
		InstanceName:            *instanceName,
		JWTSecret:               *jwtSecret,
		AnonymousDisabled:       *anonymousDisabled,
		AnonymousAllowedSubnets: subnets,
		CORSAllowedOrigins:      splitList(*corsAllowedOrigins),
		OIDC: auth.ApplicationOIDCConfig{
			IssuerURL:    *oidcIssuerURL,
			ClientID:     *oidcClientID,
			ClientSecret: *oidcClientSecret,
			RedirectURL:  *oidcRedirectURL,

			AccessTokenAudiences: splitList(*oidcAccessTokenAudience),
			AccessTokenIssuers:   splitList(*oidcAccessTokenIssuers),
			AdminGroup:           strings.TrimSpace(*oidcAdminGroup),
		},
		LDAP: auth.ApplicationLDAPConfig{
			URL:                *ldapURL,
			BindDN:             *ldapBindDN,
			BindPassword:       *ldapBindPassword,
			BaseDN:             *ldapBaseDN,
			UserFilter:         *ldapUserFilter,
			CACertFile:         *ldapCACertFile,
			StartTLS:           *ldapStartTLS,
			InsecureSkipVerify: *ldapInsecureSkipVerify,
			Debug:              *ldapDebug,
		},
	}

	if err := run(&config); err != nil {
		log.Fatal(err)
	}
}

// statusCmd implements `tileserve-go status`, a lightweight check for
// whether a tileserve-go server is already listening locally: it hits
// /healthz on the given port and reports up/down via exit code (0 up, 1
// down), without touching the database or any other server dependency.
func statusCmd(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	port := fs.String("port", envOrDefault("PORT", "80"), "port the local server is expected to listen on (env PORT)")
	_ = fs.Parse(args)

	url := "http://127.0.0.1:" + *port + "/healthz"
	client := http.Client{Timeout: 2 * time.Second}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		fmt.Printf("tileserve-go is not running on port %s: %v\n", *port, err)
		os.Exit(1)
	}

	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("tileserve-go is not running on port %s: %v\n", *port, err)
		os.Exit(1)
	}

	statusCode := resp.StatusCode
	if err := resp.Body.Close(); err != nil {
		fmt.Printf("tileserve-go is not running on port %s: %v\n", *port, err)
		os.Exit(1)
	}

	if statusCode != http.StatusOK {
		fmt.Printf("tileserve-go is not running on port %s: /healthz returned %d\n", *port, statusCode)
		os.Exit(1)
	}

	fmt.Printf("tileserve-go is running on port %s\n", *port)
}

func run(config *ApplicationConfig) error {
	if config.DBDSN == "" {
		return errors.New("db-dsn is required")
	}

	secret := []byte(config.JWTSecret)

	// ctx is canceled on SIGINT/SIGTERM, giving the sync manager and the
	// HTTP server a chance to shut down cleanly (see the goroutine after
	// srv is constructed below) rather than being killed mid-request or
	// mid-sync.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverPrivateKey, err := serverkey.EnsureLoadPrivateKey(config.KeysDir)
	if err != nil {
		return fmt.Errorf("ensure/load server key: %w", err)
	}

	serverUUID, err := serverid.EnsureServerUUID(config.KeysDir)
	if err != nil {
		return fmt.Errorf("ensure server uuid: %w", err)
	}

	st, err := initStore(ctx, config.DBDSN, config.SeedUsername, config.SeedPassword, config.OIDC.AdminGroup)
	if err != nil {
		return err
	}
	defer st.Close()

	// hub fans entity-change notices out to WebSocket clients. The store (for
	// handler mutations, via auditlog.RecordAudit) and the sync manager both
	// publish through st; it must be set before anything else uses st.
	hub := events.NewHub()
	st.SetPublisher(hub)

	go func() {
		if err := tilearchive.EnsureTileIndexes(config.DataRoot); err != nil {
			log.Printf("backfill tile indexes: %v", err)
		}
	}()

	go func() {
		if err := webserver.BackfillMapVersionBounds(ctx, st, config.DataRoot); err != nil {
			log.Printf("backfill map version bounds: %v", err)
		}
	}()

	syncManager := sync.NewManager(st, config.DataRoot, serverPrivateKey, serverUUID)
	go syncManager.Start(ctx)

	oidcAuth, ldapAuth, err := newAuthenticators(ctx, config.LDAP, config.OIDC)
	if err != nil {
		return err
	}

	spaHandler, err := spa.Handler(frontend.DistFS)
	if err != nil {
		return fmt.Errorf("build frontend handler: %w", err)
	}

	accessTokens, err := newAccessTokenAuthenticator(ctx, st, oidcAuth, config.OIDC)
	if err != nil {
		return err
	}

	mux := registerRoutes(st, config, secret, ldapAuth, oidcAuth, accessTokens, syncManager, hub, spaHandler, serverUUID)

	addr := ":" + config.Port
	srv := &http.Server{
		Addr:              addr,
		Handler:           httputil.CORS(config.CORSAllowedOrigins, corsExcludedPaths, mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	go func() {
		<-ctx.Done()
		syncManager.Stop()

		// srv.Shutdown doesn't wait for hijacked (WebSocket) connections, so
		// close them explicitly, telling each client the server is going away.
		hub.Close()

		_ = srv.Shutdown(context.Background())
	}()

	if config.InstanceName != "" {
		log.Printf("tileserve-go %q (%s) listening on %s", config.InstanceName, serverUUID, addr)
	} else {
		log.Printf("tileserve-go (%s) listening on %s", serverUUID, addr)
	}

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

// registerLayerRoutes wires up the routes for the GeoJSON layers of a map
// version, and (registerGeoObjectGroupRoutes) its geo object groups — kept
// in one call from registerRoutes, alongside that other per-version
// sub-resource, purely to keep that function's own statement count within
// funlen's limit.
func registerLayerRoutes(mux *http.ServeMux, st *store.Store, guardAuth func(http.Handler) http.Handler) {
	mux.Handle("GET /maps/{id}/version/{version}/layers", guardAuth(webserver.MapLayersListHandler(st)))
	mux.Handle("GET /maps/{id}/version/{version}/layers/{name}", guardAuth(webserver.MapLayerGetHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/layers/{name}", guardAuth(webserver.MapLayerPutHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/layers/{name}/color", guardAuth(webserver.MapLayerColorPutHandler(st)))
	mux.Handle("DELETE /maps/{id}/version/{version}/layers/{name}", guardAuth(webserver.MapLayerDeleteHandler(st)))

	registerGeoObjectGroupRoutes(mux, st, guardAuth)
}

// registerGeoObjectGroupRoutes wires up the routes for the named groups geo
// objects of a map version may belong to. Split out of registerRoutes to
// keep that function's length in check, mirroring registerLayerRoutes.
func registerGeoObjectGroupRoutes(mux *http.ServeMux, st *store.Store, guardAuth func(http.Handler) http.Handler) {
	mux.Handle("GET /maps/{id}/version/{version}/geo-object-groups", guardAuth(webserver.GeoObjectGroupsListHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/geo-object-groups/{name}", guardAuth(webserver.GeoObjectGroupPutHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/geo-object-groups/{name}/color", guardAuth(webserver.GeoObjectGroupColorPutHandler(st)))
	mux.Handle("DELETE /maps/{id}/version/{version}/geo-object-groups/{name}", guardAuth(webserver.GeoObjectGroupDeleteHandler(st)))
}

// registerServiceRoutes wires up the routes that aren't about a domain entity:
// the API description and the WebSocket over which entity changes are pushed.
// Split out of registerRoutes to keep that function's length in check.
func registerServiceRoutes(mux *http.ServeMux, st *store.Store, hub *events.Hub, corsAllowedOrigins []string, guardAuth func(http.Handler) http.Handler) {
	mux.Handle("GET /openapi.yaml", webserver.OpenAPIHandler())
	mux.Handle("GET /ws", guardAuth(webserver.WebSocketHandler(st, hub, corsAllowedOrigins)))
}

// registerRoutes builds the mux and wires up the full route table. See the
// mux.Handle calls below for the route table itself.
func registerRoutes(st *store.Store, config *ApplicationConfig, secret []byte, ldapAuth *ldap.Authenticator, oidcAuth *oidc.Authenticator, accessTokens auth.AccessTokenAuthenticator, syncManager *sync.Manager, hub *events.Hub, spaHandler http.Handler, serverUUID uuid.UUID) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/version", webserver.VersionHandler(config.InstanceName, serverUUID))
	mux.Handle("POST /login", auth.LoginHandler(secret, st, ldapAuth))
	mux.HandleFunc("/refresh", auth.RefreshHandler(secret, st))
	mux.HandleFunc("/auth/methods", oidc.AuthMethodsHandler(oidcAuth != nil))

	if oidcAuth != nil {
		mux.HandleFunc("/login/oidc", oidc.LoginHandler(oidcAuth))
		mux.HandleFunc("/login/oidc/callback", oidc.CallbackHandler(oidcAuth, secret, st))
	}

	guardAuth := func(h http.Handler) http.Handler {
		return auth.Middleware(secret, st, accessTokens, h, true)
	}

	checkAuth := func(h http.Handler) http.Handler {
		return auth.Middleware(secret, st, accessTokens, h, false)
	}

	// guardAdmin requires a valid bearer token (guardAuth) AND the global
	// is_admin permission, replacing every handler-internal
	// webserver.RequireAdmin call this refactor removes in favor of gating
	// admin-only routes once, here, at registration time.
	guardAdmin := func(h http.Handler) http.Handler {
		return guardAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !webserver.RequireAdmin(w, r, st) {
				return
			}

			h.ServeHTTP(w, r)
		}))
	}

	// The SPA's own page (index.html, plus its JS/CSS asset chunks) is
	// public — it must be reachable before a token exists. "/" (no method)
	// is the least-specific pattern http.ServeMux can match on both path
	// and method, so it catches "/", "/login", "/ui" and any "/ui/..."
	// deep link without ever shadowing a more specific API route
	// registered elsewhere, regardless of registration order. It must stay
	// unpinned rather than "GET /": since some other routes here (e.g.
	// /healthz, /refresh) are themselves registered without a method,
	// pairing "GET /" against them is an ambiguous conflict ServeMux
	// rejects at startup — more specific in method, less specific in path,
	// and neither dominates the other.
	mux.Handle("/", spaHandler)

	registerServiceRoutes(mux, st, hub, config.CORSAllowedOrigins, guardAuth)

	mux.Handle("GET /maps", guardAuth(webserver.MapsListHandler(st)))
	mux.Handle("POST /maps", guardAuth(webserver.MapCreateHandler(st)))

	mux.Handle("GET /maps/{id}", guardAuth(webserver.GetMapHandler(st)))
	mux.Handle("PUT /maps/{id}", guardAuth(webserver.UpdateMapHandler(st)))
	mux.Handle("DELETE /maps/{id}", guardAuth(webserver.DeleteMapHandler(st, config.DataRoot)))

	mux.Handle("POST /maps/{id}/upload", guardAuth(webserver.UploadMapVersionHandler(st, config.DataRoot)))
	mux.Handle("POST /maps/{id}/copy", guardAuth(webserver.MapCopyHandler(st, config.DataRoot)))
	mux.Handle("GET /maps/{id}/versions", guardAuth(webserver.MapVersionsHandler(st)))

	mux.Handle("GET /maps/{id}/permissions", guardAuth(webserver.MapPermissionsListHandler(st)))
	mux.Handle("PUT /maps/{id}/permissions/{username}", guardAuth(webserver.MapPermissionSetHandler(st)))
	mux.Handle("DELETE /maps/{id}/permissions/{username}", guardAuth(webserver.MapPermissionDeleteHandler(st)))

	mux.Handle("GET /maps/{id}/group-permissions", guardAuth(webserver.GroupMapPermissionsListHandler(st)))
	mux.Handle("PUT /maps/{id}/group-permissions/{groupId}", guardAuth(webserver.GroupMapPermissionSetHandler(st)))
	mux.Handle("DELETE /maps/{id}/group-permissions/{groupId}", guardAuth(webserver.GroupMapPermissionDeleteHandler(st)))

	mux.Handle("GET /maps/{id}/aliases", guardAuth(webserver.MapAliasesListHandler(st)))
	mux.Handle("GET /maps/{id}/aliases/{alias}", guardAuth(webserver.MapAliasGetHandler(st)))
	mux.Handle("PUT /maps/{id}/aliases/{alias}", guardAuth(webserver.MapAliasSetHandler(st)))
	mux.Handle("DELETE /maps/{id}/aliases/{alias}", guardAuth(webserver.MapAliasDeleteHandler(st)))

	mux.Handle("GET /maps/{id}/owner", guardAuth(webserver.MapOwnerGetHandler(st)))
	mux.Handle("PUT /maps/{id}/owner", guardAuth(webserver.MapOwnerSetHandler(st)))

	mux.Handle("DELETE /maps/{id}/version/{version}", guardAdmin(webserver.MapVersionDeleteHandler(st, config.DataRoot)))
	mux.Handle("GET /maps/{id}/version/{version}/bounds", guardAuth(webserver.MapVersionBoundsHandler(st, config.DataRoot)))
	mux.Handle("GET /maps/{id}/version/{version}/archive", guardAuth(webserver.MapVersionArchiveHandler(st, config.DataRoot)))
	mux.Handle("GET /maps/{id}/version/{version}/download", guardAdmin(webserver.MapVersionDownloadHandler(st, config.DataRoot)))

	mux.Handle("GET /maps/{id}/version/{version}/geo-objects", guardAuth(webserver.GeoObjectsListHandler(st)))
	mux.Handle("POST /maps/{id}/version/{version}/geo-objects", guardAuth(webserver.GeoObjectCreateHandler(st)))
	mux.Handle("GET /maps/{id}/version/{version}/geo-objects/{objectId}", guardAuth(webserver.GeoObjectGetHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/geo-objects/{objectId}", guardAuth(webserver.GeoObjectUpdateHandler(st)))
	mux.Handle("DELETE /maps/{id}/version/{version}/geo-objects/{objectId}", guardAuth(webserver.GeoObjectDeleteHandler(st)))

	registerLayerRoutes(mux, st, guardAuth)

	// Raw extracted tile file serving — the one route reachable without a
	// bearer token (map.AnonymousAllowed, unless AnonymousDisabled or the
	// client's IP falls outside AnonymousAllowedSubnets), hence checkAuth
	// not guardAuth. Method intentionally unpinned, matching prior behavior
	// (only http.FileServer decides). Both patterns point at the same
	// handler: the exact pattern preserves a 404 for a
	// no-trailing-slash/no-file request instead of ServeMux's
	// redirect-to-trailing-slash that a lone "..." wildcard registration
	// would otherwise trigger.
	mux.Handle("/maps/{id}/version/{version}", checkAuth(webserver.ServeMapVersionFileHandler(st, config.DataRoot, config.AnonymousDisabled, config.AnonymousAllowedSubnets)))
	mux.Handle("/maps/{id}/version/{version}/{filepath...}", checkAuth(webserver.ServeMapVersionFileHandler(st, config.DataRoot, config.AnonymousDisabled, config.AnonymousAllowedSubnets)))

	mux.Handle("GET /users", guardAuth(webserver.UsersListHandler(st)))
	mux.Handle("POST /users", guardAdmin(webserver.UserCreateHandler(st)))
	mux.Handle("PUT /users/{username}", guardAdmin(webserver.UserUpdateHandler(st)))
	mux.Handle("DELETE /users/{username}", guardAdmin(webserver.UserDeleteHandler(st)))

	mux.Handle("GET /groups", guardAuth(webserver.GroupsListHandler(st)))
	mux.Handle("POST /groups", guardAdmin(webserver.GroupCreateHandler(st)))
	mux.Handle("GET /groups/{id}", guardAuth(webserver.GroupGetHandler(st)))
	mux.Handle("PUT /groups/{id}", guardAdmin(webserver.GroupUpdateHandler(st)))
	mux.Handle("DELETE /groups/{id}", guardAdmin(webserver.GroupDeleteHandler(st)))

	mux.Handle("GET /users/{username}/api-keys", guardAdmin(webserver.APIKeysListHandler(st)))
	mux.Handle("POST /users/{username}/api-keys", guardAdmin(webserver.APIKeyCreateHandler(st)))
	mux.Handle("DELETE /users/{username}/api-keys/{id}", guardAdmin(webserver.APIKeyDeleteHandler(st)))
	mux.Handle("GET /users/{username}/api-keys/{id}/scopes", guardAdmin(webserver.APIKeyScopesListHandler(st)))
	mux.Handle("DELETE /users/{username}/api-keys/{id}/scopes", guardAdmin(webserver.APIKeyScopesClearHandler(st)))
	mux.Handle("PUT /users/{username}/api-keys/{id}/scopes/{mapId}", guardAdmin(webserver.APIKeyScopeSetHandler(st)))
	mux.Handle("DELETE /users/{username}/api-keys/{id}/scopes/{mapId}", guardAdmin(webserver.APIKeyScopeDeleteHandler(st)))

	mux.Handle("GET /sync/remotes", guardAdmin(webserver.SyncRemotesListHandler(st)))
	mux.Handle("POST /sync/remotes", guardAdmin(webserver.SyncRemoteCreateHandler(st, syncManager)))
	mux.Handle("GET /sync/remotes/{id}", guardAdmin(webserver.SyncRemoteGetHandler(st)))
	mux.Handle("PUT /sync/remotes/{id}", guardAdmin(webserver.SyncRemoteUpdateHandler(st)))
	mux.Handle("DELETE /sync/remotes/{id}", guardAdmin(webserver.SyncRemoteDeleteHandler(st)))
	mux.Handle("POST /sync/remotes/{id}/trigger", guardAdmin(webserver.SyncRemoteTriggerHandler(st, syncManager)))
	mux.Handle("GET /sync/remotes/{id}/logs", guardAdmin(webserver.SyncRemoteLogsHandler(syncManager)))
	mux.Handle("GET /sync/remotes/{id}/remote-maps", guardAdmin(webserver.SyncRemoteRemoteMapsHandler(syncManager)))
	mux.Handle("GET /sync/remotes/{id}/selected-maps", guardAdmin(webserver.SyncRemoteSelectedMapsHandler(st)))

	mux.Handle("POST /keys/generate", guardAdmin(webserver.GenerateKeyPairHandler(st)))
	mux.Handle("GET /server/public-key", guardAdmin(webserver.ServerPublicKeyHandler(st, config.KeysDir)))
	mux.Handle("GET /audit-logs", guardAdmin(auditlog.AuditLogsCollectionHandler(st)))
	mux.Handle("GET /permissions", guardAdmin(webserver.PermissionsCollectionHandler(st)))
	mux.Handle("GET /permissions/me", guardAuth(webserver.CurrentPermissionsHandler(st)))

	return mux
}

func initStore(ctx context.Context, dbDSN, seedUsername, seedPassword, oidcAdminGroup string) (*store.Store, error) {
	st, err := store.NewStore(ctx, dbDSN)
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}

	if err := st.Migrate(ctx); err != nil {
		st.Close()

		return nil, fmt.Errorf("migrate: %w", err)
	}

	if seedUsername != "" && seedPassword != "" {
		if err := st.SeedUser(ctx, seedUsername, seedPassword); err != nil {
			st.Close()

			return nil, fmt.Errorf("seed user: %w", err)
		}
	}

	if err := ensureOIDCAdminGroup(ctx, st, oidcAdminGroup); err != nil {
		st.Close()

		return nil, err
	}

	return st, nil
}

// ensureOIDCAdminGroup gives the group linked to the OIDC groups claim
// value adminGroup admin (see store.EnsureOIDCAdminGroup), if one is
// configured. It runs on every startup so the configuration stays
// authoritative even if the flag was cleared in the UI meanwhile.
func ensureOIDCAdminGroup(ctx context.Context, st *store.Store, adminGroup string) error {
	if adminGroup == "" {
		return nil
	}

	changed, err := st.EnsureOIDCAdminGroup(ctx, adminGroup)
	if err != nil {
		return err
	}

	if changed {
		log.Printf("oidc: granted admin to members of OIDC group %q", adminGroup)
	}

	return nil
}

// newAccessTokenAuthenticator builds the authenticator for OIDC access
// tokens presented directly as API bearer tokens, or returns a nil
// interface (not a typed nil) if that isn't enabled.
func newAccessTokenAuthenticator(ctx context.Context, st *store.Store, oidcAuth *oidc.Authenticator, oidcConfig auth.ApplicationOIDCConfig) (auth.AccessTokenAuthenticator, error) {
	a, err := oidc.NewAccessTokenAuthenticator(ctx, st, oidcAuth, oidcConfig.AccessTokenIssuers, oidcConfig.AccessTokenAudiences)
	if err != nil {
		return nil, fmt.Errorf("init oidc access tokens: %w", err)
	}

	if a == nil {
		return nil, nil
	}

	return a, nil
}

func newAuthenticators(ctx context.Context, ldapConfig auth.ApplicationLDAPConfig, oidcConfig auth.ApplicationOIDCConfig) (*oidc.Authenticator, *ldap.Authenticator, error) {
	oidcAuth, err := auth.NewOIDCAuthenticator(ctx, oidcConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("init oidc: %w", err)
	}

	ldapAuth, err := auth.NewLDAPAuthenticator(ldapConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("init ldap: %w", err)
	}

	return oidcAuth, ldapAuth, nil
}
