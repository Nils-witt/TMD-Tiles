// Command tileserve-go serves versioned map tile pyramids and geo objects
// over HTTP, backed by PostgreSQL and protected by JWT-based authentication.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/frontend"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/auth/oidc"
	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/mcpserver"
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

	// ArchivePerms are the permissions of the pre-built version archives
	// under DataRoot (see tilearchive.ArchivePerms).
	ArchivePerms tilearchive.ArchivePerms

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

	// TrustedProxies lists the reverse proxies (as CIDR subnets) whose
	// X-Forwarded-For/X-Real-IP headers are believed when working out a
	// request's client IP. Empty trusts none, so the connection's remote
	// address is always used.
	TrustedProxies []*net.IPNet

	// CORSAllowedOrigins lists the origins (or "*") allowed to call the API
	// cross-origin. Empty disables CORS entirely, leaving browsers to block
	// cross-origin requests as before.
	CORSAllowedOrigins []string

	OIDC auth.ApplicationOIDCConfig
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

// parseFileMode parses raw, an octal permission mode such as 0644, 644 or
// 0o644, as used by -archive-file-mode and -archive-dir-mode. Only
// permission bits are accepted: setuid, setgid and the sticky bit have no
// business on archive files.
func parseFileMode(raw string) (fs.FileMode, error) {
	digits := strings.TrimPrefix(strings.TrimSpace(raw), "0o")

	mode, err := strconv.ParseUint(digits, 8, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid octal mode %q", raw)
	}

	if mode&^uint64(fs.ModePerm) != 0 {
		return 0, fmt.Errorf("mode %q has bits outside %#o", raw, fs.ModePerm)
	}

	return fs.FileMode(mode), nil
}

// parseArchivePerms parses the -archive-file-mode and -archive-dir-mode
// values (see parseFileMode). Split out of main to keep that function's
// length in check.
func parseArchivePerms(fileRaw, dirRaw string) (tilearchive.ArchivePerms, error) {
	file, err := parseFileMode(fileRaw)
	if err != nil {
		return tilearchive.ArchivePerms{}, fmt.Errorf("archive-file-mode: %w", err)
	}

	dir, err := parseFileMode(dirRaw)
	if err != nil {
		return tilearchive.ArchivePerms{}, fmt.Errorf("archive-dir-mode: %w", err)
	}

	return tilearchive.ArchivePerms{File: file, Dir: dir}, nil
}

// parseSubnets parses a comma-separated list of CIDR subnets (e.g.
// "10.0.0.0/8,192.168.1.0/24") into their parsed form, skipping blank
// entries. An empty or all-blank raw value returns a nil slice. A bare IP
// address is accepted as a single-host subnet, since a list of trusted
// proxies is often just their addresses.
func parseSubnets(raw string) ([]*net.IPNet, error) {
	var subnets []*net.IPNet

	for entry := range strings.SplitSeq(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		if ip := net.ParseIP(entry); ip != nil {
			bits := 8 * len(ip.To16())
			if ip4 := ip.To4(); ip4 != nil {
				ip, bits = ip4, 8*net.IPv4len
			}

			subnets = append(subnets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})

			continue
		}

		_, subnet, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q: %w", entry, err)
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
	archiveFileMode := flag.String("archive-file-mode", envOrDefault("ARCHIVE_FILE_MODE", fmt.Sprintf("%#o", tilearchive.DefaultArchivePerms.File)), "octal permissions of the pre-built version archives in <data-root>/archives, e.g. 0644 to let another local user read them; applied to existing archives at startup (env ARCHIVE_FILE_MODE)")
	archiveDirMode := flag.String("archive-dir-mode", envOrDefault("ARCHIVE_DIR_MODE", fmt.Sprintf("%#o", tilearchive.DefaultArchivePerms.Dir)), "octal permissions of the <data-root>/archives directory, e.g. 0755 together with -archive-file-mode 0644; applied at startup (env ARCHIVE_DIR_MODE)")
	keysDir := flag.String("keys-dir", envOrDefault("KEYS_DIR", "./data/keys"), "directory for storing key pairs (env KEYS_DIR)")
	jwtSecret := flag.String("jwt-secret", envOrDefault("JWT_SECRET", ""), "secret used to sign and verify JWTs (env JWT_SECRET)")
	dbDSN := flag.String("db-dsn", envOrDefault("DATABASE_URL", "postgres://user:pass@localhost:5432/db"), "postgres connection string, e.g. postgres://user:pass@host:5432/db (env DATABASE_URL)")
	seedUsername := flag.String("seed-username", envOrDefault("SEED_USERNAME", "admin"), "username to create on startup if it doesn't already exist (env SEED_USERNAME)")
	seedPassword := flag.String("seed-password", envOrDefault("SEED_PASSWORD", "admin"), "password for -seed-username (env SEED_PASSWORD)")
	port := flag.String("port", envOrDefault("PORT", "80"), "port to listen on (env PORT)")
	instanceName := flag.String("instance-name", envOrDefault("INSTANCE_NAME", ""), "human-readable name of this instance, shown in the UI and /version (env INSTANCE_NAME)")
	anonymousDisabled := flag.Bool("anonymous-disabled", envBool("ANONYMOUS_DISABLED"), "disable anonymous tile access server-wide, overriding any map's anonymousAllowed setting (env ANONYMOUS_DISABLED)")
	anonymousAllowedSubnets := flag.String("anonymous-allowed-subnets", envOrDefault("ANONYMOUS_ALLOWED_SUBNETS", ""), "comma-separated CIDR subnets allowed to use anonymous tile access when enabled, e.g. 10.0.0.0/8,192.168.1.0/24; empty means unrestricted (env ANONYMOUS_ALLOWED_SUBNETS)")
	trustedProxies := flag.String("trusted-proxies", envOrDefault("TRUSTED_PROXIES", ""), "comma-separated CIDR subnets or IPs of reverse proxies whose X-Forwarded-For/X-Real-IP headers are trusted for the client IP, e.g. 10.0.0.1,172.16.0.0/12; empty, the default, ignores those headers and uses the connection's address (env TRUSTED_PROXIES)")
	corsAllowedOrigins := flag.String("cors-allowed-origins", envOrDefault("CORS_ALLOWED_ORIGINS", ""), "comma-separated origins allowed to call the API and open the /ws WebSocket cross-origin, e.g. https://app.example.com, or * for any; empty disables CORS; /login, /refresh, /auth/methods and /ui never get CORS headers (env CORS_ALLOWED_ORIGINS)")
	oidcIssuerURL := flag.String("oidc-issuer-url", envOrDefault("OIDC_ISSUER_URL", ""), "OpenID Connect issuer URL; set together with -oidc-client-id, -oidc-client-secret and -oidc-redirect-url to enable SSO login (env OIDC_ISSUER_URL)")
	oidcClientID := flag.String("oidc-client-id", envOrDefault("OIDC_CLIENT_ID", ""), "OpenID Connect client id (env OIDC_CLIENT_ID)")
	oidcClientSecret := flag.String("oidc-client-secret", envOrDefault("OIDC_CLIENT_SECRET", ""), "OpenID Connect client secret (env OIDC_CLIENT_SECRET)")
	oidcRedirectURL := flag.String("oidc-redirect-url", envOrDefault("OIDC_REDIRECT_URL", ""), "OpenID Connect redirect URL, must exactly match what's registered with the provider, e.g. https://tiles.example.com/login/oidc/callback (env OIDC_REDIRECT_URL)")
	oidcAccessTokenAudience := flag.String("oidc-access-token-audience", envOrDefault("OIDC_ACCESS_TOKEN_AUDIENCE", ""), "comma-separated audiences; if set, also accept JWT access tokens from the OpenID Connect login provider and -oidc-access-token-issuers directly as API bearer tokens, provided their aud claim contains at least one of these values (often the client id or a dedicated API audience) (env OIDC_ACCESS_TOKEN_AUDIENCE)")
	oidcAccessTokenIssuers := flag.String("oidc-access-token-issuers", envOrDefault("OIDC_ACCESS_TOKEN_ISSUERS", ""), "comma-separated issuer URLs whose JWT access tokens are accepted as API bearer tokens in addition to -oidc-issuer-url's; each is discovered via its /.well-known/openid-configuration; requires -oidc-access-token-audience, but not OpenID Connect login (env OIDC_ACCESS_TOKEN_ISSUERS)")
	oidcAdminGroup := flag.String("oidc-admin-group", envOrDefault("OIDC_ADMIN_GROUP", ""), "groups claim value whose members are admins: the group linked to it is given admin on every startup, and membership follows the claim at each login (env OIDC_ADMIN_GROUP)")

	flag.Parse()

	subnets, err := parseSubnets(*anonymousAllowedSubnets)
	if err != nil {
		log.Fatalf("anonymous-allowed-subnets: %v", err)
	}

	proxies, err := parseSubnets(*trustedProxies)
	if err != nil {
		log.Fatalf("trusted-proxies: %v", err)
	}

	archivePerms, err := parseArchivePerms(*archiveFileMode, *archiveDirMode)
	if err != nil {
		log.Fatal(err)
	}

	config := ApplicationConfig{
		DataRoot:                *dataRoot,
		ArchivePerms:            archivePerms,
		KeysDir:                 *keysDir,
		DBDSN:                   *dbDSN,
		SeedUsername:            *seedUsername,
		SeedPassword:            *seedPassword,
		Port:                    *port,
		InstanceName:            *instanceName,
		JWTSecret:               *jwtSecret,
		AnonymousDisabled:       *anonymousDisabled,
		AnonymousAllowedSubnets: subnets,
		TrustedProxies:          proxies,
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

// ensureServerUUID loads (or creates) this instance's persistent server UUID
// and, when serverid.EnsureServerUUID had to replace a legacy non-v7 one,
// warns the operator: every sync remote this instance was registered on
// still knows it by the old id and rejects its requests until re-registered.
func ensureServerUUID(keysDir string) (uuid.UUID, error) {
	id, replaced, err := serverid.EnsureServerUUID(keysDir)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("ensure server uuid: %w", err)
	}

	if replaced != uuid.Nil {
		log.Printf("WARNING: replaced legacy server uuid %s with UUIDv7 %s; "+
			"on every remote this server syncs from, re-register its public key as an API key under the new id", replaced, id)
	}

	return id, nil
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

	serverUUID, err := ensureServerUUID(config.KeysDir)
	if err != nil {
		return err
	}

	st, err := initStore(ctx, config.DBDSN, config.SeedUsername, config.SeedPassword, config.OIDC.AdminGroup)
	if err != nil {
		return err
	}
	defer st.Close()

	// hub fans entity-change notices out to WebSocket clients. The store (for
	// handler mutations, via auditlog.Record) and the sync manager both
	// publish through st; it must be set before anything else uses st.
	hub := events.NewHub()
	st.SetPublisher(hub)

	go func() {
		if err := tilearchive.EnsureTileIndexes(config.DataRoot, config.ArchivePerms); err != nil {
			log.Printf("backfill tile indexes: %v", err)
		}
	}()

	go func() {
		if err := webserver.BackfillMapVersionBounds(ctx, st, config.DataRoot); err != nil {
			log.Printf("backfill map version bounds: %v", err)
		}
	}()

	syncManager := sync.NewManager(st, config.DataRoot, config.ArchivePerms, serverPrivateKey, serverUUID)
	go syncManager.Start(ctx)

	oidcAuth, err := auth.NewOIDCAuthenticator(ctx, config.OIDC)
	if err != nil {
		return fmt.Errorf("init oidc: %w", err)
	}

	spaHandler, err := spa.Handler(frontend.DistFS)
	if err != nil {
		return fmt.Errorf("build frontend handler: %w", err)
	}

	accessTokens, err := newAccessTokenAuthenticator(ctx, st, oidcAuth, config.OIDC)
	if err != nil {
		return err
	}

	mux := registerRoutes(st, config, secret, oidcAuth, accessTokens, syncManager, hub, spaHandler, serverUUID)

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
// the API description, the WebSocket over which entity changes are pushed and
// the MCP server. Split out of registerRoutes to keep that function's length
// in check.
func registerServiceRoutes(mux *http.ServeMux, st *store.Store, hub *events.Hub, config *ApplicationConfig, guardAuth, guardAdmin func(http.Handler) http.Handler) {
	mux.Handle("GET /openapi.yaml", webserver.OpenAPIHandler())
	mux.Handle("GET /ws", guardAuth(webserver.WebSocketHandler(st, hub, config.CORSAllowedOrigins)))
	registerMCPRoutes(mux, st, config, guardAuth, guardAdmin)
}

// registerMCPRoutes wires up the MCP server and the management of the MCP
// tokens that authenticate on it. The MCP tools delegate to the REST
// handlers (see mcpHandlers), unwrapped, since the /mcp request itself is
// authenticated once, by an MCP token (auth.MCPTokenMiddleware); no other
// kind of bearer token is accepted there. See mcpserver.NewHandler. The
// /mcp method is left unpinned so that a GET (the optional SSE stream,
// unsupported by this stateless server) gets the MCP handler's 405 rather
// than the SPA.
//
// The token routes take only regular tokens (guardAuth/guardAdmin), so an
// MCP token can't be used to mint or list more of them. Split out of
// registerServiceRoutes to keep that function's length in check.
func registerMCPRoutes(mux *http.ServeMux, st *store.Store, config *ApplicationConfig, guardAuth, guardAdmin func(http.Handler) http.Handler) {
	mux.Handle("/mcp", auth.MCPTokenMiddleware(st, mcpserver.NewHandler(mcpHandlers(st, config.DataRoot, config.ArchivePerms))))

	mux.Handle("GET /mcp-tokens", guardAuth(webserver.MCPTokensListHandler(st)))
	mux.Handle("POST /mcp-tokens", guardAuth(webserver.MCPTokenCreateHandler(st)))
	mux.Handle("DELETE /mcp-tokens/{id}", guardAuth(webserver.MCPTokenDeleteHandler(st)))
	mux.Handle("GET /users/{username}/mcp-tokens", guardAdmin(webserver.UserMCPTokensListHandler(st)))
	mux.Handle("DELETE /users/{username}/mcp-tokens/{id}", guardAdmin(webserver.UserMCPTokenDeleteHandler(st)))
}

// mcpHandlers are the REST handlers behind the MCP tools: the same ones
// registered on the matching public routes, with the same admin-only gate
// on deleting a version, but without the auth middleware.
func mcpHandlers(st *store.Store, dataRoot string, archivePerms tilearchive.ArchivePerms) mcpserver.Handlers {
	return mcpserver.Handlers{
		ListMaps:    webserver.MapsListHandler(st),
		CreateMap:   webserver.MapCreateHandler(st),
		GetMap:      webserver.GetMapHandler(st),
		UpdateMap:   webserver.UpdateMapHandler(st),
		DeleteMap:   webserver.DeleteMapHandler(st, dataRoot),
		CopyMap:     webserver.MapCopyHandler(st, dataRoot, archivePerms),
		GetMapOwner: webserver.MapOwnerGetHandler(st),
		SetMapOwner: webserver.MapOwnerSetHandler(st),

		ListMapVersions:     webserver.MapVersionsHandler(st),
		GetMapVersionBounds: webserver.MapVersionBoundsHandler(st, dataRoot),
		DeleteMapVersion:    webserver.AdminOnly(st, webserver.MapVersionDeleteHandler(st, dataRoot)),

		ListMapAliases: webserver.MapAliasesListHandler(st),
		GetMapAlias:    webserver.MapAliasGetHandler(st),
		SetMapAlias:    webserver.MapAliasSetHandler(st),
		DeleteMapAlias: webserver.MapAliasDeleteHandler(st),

		ListLayers:    webserver.MapLayersListHandler(st),
		GetLayer:      webserver.MapLayerGetHandler(st),
		PutLayer:      webserver.MapLayerPutHandler(st),
		SetLayerColor: webserver.MapLayerColorPutHandler(st),
		DeleteLayer:   webserver.MapLayerDeleteHandler(st),

		ListGeoObjects:  webserver.GeoObjectsListHandler(st),
		CreateGeoObject: webserver.GeoObjectCreateHandler(st),
		GetGeoObject:    webserver.GeoObjectGetHandler(st),
		UpdateGeoObject: webserver.GeoObjectUpdateHandler(st),
		DeleteGeoObject: webserver.GeoObjectDeleteHandler(st),

		ListGeoObjectGroups:    webserver.GeoObjectGroupsListHandler(st),
		PutGeoObjectGroup:      webserver.GeoObjectGroupPutHandler(st),
		SetGeoObjectGroupColor: webserver.GeoObjectGroupColorPutHandler(st),
		DeleteGeoObjectGroup:   webserver.GeoObjectGroupDeleteHandler(st),
	}
}

// registerTileFileRoutes wires up raw extracted tile file serving, the one
// route reachable without a bearer token (map.AnonymousAllowed, unless
// AnonymousDisabled or the client's IP falls outside
// AnonymousAllowedSubnets), hence checkAuth not guardAuth. Method
// intentionally unpinned, matching prior behavior (only http.FileServer
// decides). Both patterns point at the same handler: the exact pattern
// preserves a 404 for a no-trailing-slash/no-file request instead of
// ServeMux's redirect-to-trailing-slash that a lone "..." wildcard
// registration would otherwise trigger. Split out of registerRoutes to keep
// that function's length in check.
func registerTileFileRoutes(mux *http.ServeMux, st *store.Store, config *ApplicationConfig, checkAuth func(http.Handler) http.Handler) {
	serveTile := checkAuth(webserver.ServeMapVersionFileHandler(st, config.DataRoot, webserver.AnonymousTileAccess{
		Disabled:       config.AnonymousDisabled,
		AllowedSubnets: config.AnonymousAllowedSubnets,
		TrustedProxies: config.TrustedProxies,
	}))
	mux.Handle("/maps/{id}/version/{version}", serveTile)
	mux.Handle("/maps/{id}/version/{version}/{filepath...}", serveTile)
}

// registerRoutes builds the mux and wires up the full route table. See the
// mux.Handle calls below for the route table itself.
func registerRoutes(st *store.Store, config *ApplicationConfig, secret []byte, oidcAuth *oidc.Authenticator, accessTokens auth.AccessTokenAuthenticator, syncManager *sync.Manager, hub *events.Hub, spaHandler http.Handler, serverUUID uuid.UUID) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/version", webserver.VersionHandler(config.InstanceName, serverUUID))
	mux.Handle("POST /login", auth.LoginHandler(secret, st, auth.NewLoginLimiter(config.TrustedProxies)))
	mux.HandleFunc("/refresh", auth.RefreshHandler(secret, st))
	mux.HandleFunc("/auth/methods", oidc.AuthMethodsHandler(oidcAuth != nil))

	if oidcAuth != nil {
		mux.HandleFunc("/login/oidc", oidc.LoginHandler(oidcAuth))
		mux.HandleFunc("/login/oidc/callback", oidc.CallbackHandler(oidcAuth, secret, st))
		mux.HandleFunc("/login/oidc/backchannel-logout", oidc.BackchannelLogoutHandler(oidcAuth, st))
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
		return guardAuth(webserver.AdminOnly(st, h))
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

	registerServiceRoutes(mux, st, hub, config, guardAuth, guardAdmin)

	mux.Handle("GET /maps", guardAuth(webserver.MapsListHandler(st)))
	mux.Handle("POST /maps", guardAuth(webserver.MapCreateHandler(st)))

	mux.Handle("GET /maps/{id}", guardAuth(webserver.GetMapHandler(st)))
	mux.Handle("PUT /maps/{id}", guardAuth(webserver.UpdateMapHandler(st)))
	mux.Handle("DELETE /maps/{id}", guardAuth(webserver.DeleteMapHandler(st, config.DataRoot)))

	mux.Handle("POST /maps/{id}/upload", guardAuth(webserver.UploadMapVersionHandler(st, config.DataRoot, config.ArchivePerms)))
	mux.Handle("POST /maps/{id}/copy", guardAuth(webserver.MapCopyHandler(st, config.DataRoot, config.ArchivePerms)))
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

	registerTileFileRoutes(mux, st, config, checkAuth)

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
