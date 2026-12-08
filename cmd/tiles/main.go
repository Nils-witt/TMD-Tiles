// Command tiles serves versioned map tile pyramids and geo objects
// over HTTP, backed by PostgreSQL and protected by JWT-based authentication.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/buildinfo"
	"nilswitt.dev/tmd-kit/health"
	"nilswitt.dev/tmd-kit/logout"
	"nilswitt.dev/tmd-kit/oidcauth"
	"nilswitt.dev/tmd-kit/serverid"
	"nilswitt.dev/tmd-kit/serverkey"

	"nilswitt.dev/tmd-tiles/frontend"
	"nilswitt.dev/tmd-tiles/internal/addresssync"
	"nilswitt.dev/tmd-tiles/internal/auth"
	"nilswitt.dev/tmd-tiles/internal/auth/oidc"
	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/httputil"
	"nilswitt.dev/tmd-tiles/internal/router"
	"nilswitt.dev/tmd-tiles/internal/store"
	"nilswitt.dev/tmd-tiles/internal/sync"
	"nilswitt.dev/tmd-tiles/internal/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/webserver"
	"nilswitt.dev/tmd-tiles/internal/webserver/spa"
)

type ApplicationConfig struct {
	DataRoot string
	KeysDir  string

	ArchivePerms tilearchive.ArchivePerms

	JWTSecret string

	DBDSN string

	Port string

	InstanceName string

	// AnonymousDisabled overrides every map's AnonymousAllowed flag.
	AnonymousDisabled bool

	// AnonymousAllowedSubnets limits anonymous tile access to these subnets;
	// empty means unrestricted.
	AnonymousAllowedSubnets []*net.IPNet

	// TrustedProxies are the proxies whose X-Forwarded-For/X-Real-IP headers
	// are believed; empty trusts none.
	TrustedProxies []*net.IPNet

	// CORSAllowedOrigins may contain "*"; empty disables CORS.
	CORSAllowedOrigins []string

	SessionLifetimes store.SessionLifetimes

	// SyncAllowHTTP lets sync remotes use a plain http:// base URL.
	SyncAllowHTTP bool

	AddressServer AddressServerConfig

	// AuditLogRetention is how long audit log entries are kept; 0 keeps them
	// forever.
	AuditLogRetention time.Duration

	OIDC auth.ApplicationOIDCConfig

	Logout LogoutConfig

	Discovery DiscoveryConfig
}

// AddressServerConfig connects to an address-serv instance for address
// search and per-map geo object sync. An empty URL turns both off.
type AddressServerConfig struct {
	URL       string
	Token     string
	AllowHTTP bool
	// SyncInterval is how often every map is pushed in full.
	SyncInterval time.Duration
	// Discover finds the address server and its token through service
	// discovery instead of URL and Token.
	Discover bool
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}

func envBool(key string) bool {
	return os.Getenv(key) == "true"
}

func splitList(raw string) []string {
	var values []string

	for entry := range strings.SplitSeq(raw, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			values = append(values, entry)
		}
	}

	return values
}

// parseFileMode accepts 0644, 644 or 0o644. Setuid, setgid and the sticky bit
// are rejected: they have no business on archive files.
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

func parseSessionLifetimes(maxRaw, idleRaw string) (store.SessionLifetimes, error) {
	maxLifetime, err := time.ParseDuration(maxRaw)
	if err != nil {
		return store.SessionLifetimes{}, fmt.Errorf("session-max-lifetime: %w", err)
	}

	idle, err := time.ParseDuration(idleRaw)
	if err != nil {
		return store.SessionLifetimes{}, fmt.Errorf("session-idle-timeout: %w", err)
	}

	lifetimes := store.SessionLifetimes{Max: maxLifetime, Idle: idle}
	if err := lifetimes.Validate(); err != nil {
		return store.SessionLifetimes{}, err
	}

	return lifetimes, nil
}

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

// parseSubnets accepts a bare IP as a single-host subnet, since a list of
// trusted proxies is often just their addresses.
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

func main() {
	if len(os.Args) > 1 && os.Args[1] == health.CommandName {
		os.Exit(healthcheck(os.Stdout))
	}

	dataRoot := flag.String("data-root", envOrDefault("DATA_ROOT", "./data/overlays"), "directory to serve files from (env DATA_ROOT)")
	archiveFileMode := flag.String("archive-file-mode", envOrDefault("ARCHIVE_FILE_MODE", fmt.Sprintf("%#o", tilearchive.DefaultArchivePerms.File)), "octal permissions of the pre-built version archives in <data-root>/archives, e.g. 0644 to let another local user read them; applied to existing archives at startup (env ARCHIVE_FILE_MODE)")
	archiveDirMode := flag.String("archive-dir-mode", envOrDefault("ARCHIVE_DIR_MODE", fmt.Sprintf("%#o", tilearchive.DefaultArchivePerms.Dir)), "octal permissions of the <data-root>/archives directory, e.g. 0755 together with -archive-file-mode 0644; applied at startup (env ARCHIVE_DIR_MODE)")
	keysDir := flag.String("keys-dir", envOrDefault("KEYS_DIR", "./data/keys"), "directory for storing key pairs (env KEYS_DIR)")
	jwtSecret := flag.String("jwt-secret", envOrDefault("JWT_SECRET", ""), "secret used to sign and verify login JWTs, at least 32 bytes; if empty, one is generated and kept in -keys-dir, so instances sharing a database must share this flag or the keys directory (env JWT_SECRET)")
	dbDSN := flag.String("db-dsn", envOrDefault("DATABASE_URL", "postgres://user:pass@localhost:5432/db"), "postgres connection string, e.g. postgres://user:pass@host:5432/db (env DATABASE_URL)")
	port := flag.String("port", envOrDefault("PORT", "80"), "port to listen on (env PORT)")
	instanceName := flag.String("instance-name", envOrDefault("INSTANCE_NAME", ""), "human-readable name of this instance, shown in the UI and /version (env INSTANCE_NAME)")
	anonymousDisabled := flag.Bool("anonymous-disabled", envBool("ANONYMOUS_DISABLED"), "disable anonymous tile access server-wide, overriding any map's anonymousAllowed setting (env ANONYMOUS_DISABLED)")
	anonymousAllowedSubnets := flag.String("anonymous-allowed-subnets", envOrDefault("ANONYMOUS_ALLOWED_SUBNETS", ""), "comma-separated CIDR subnets allowed to use anonymous tile access when enabled, e.g. 10.0.0.0/8,192.168.1.0/24; empty means unrestricted (env ANONYMOUS_ALLOWED_SUBNETS)")
	trustedProxies := flag.String("trusted-proxies", envOrDefault("TRUSTED_PROXIES", ""), "comma-separated CIDR subnets or IPs of reverse proxies whose X-Forwarded-For/X-Real-IP headers are trusted for the client IP, e.g. 10.0.0.1,172.16.0.0/12; empty, the default, ignores those headers and uses the connection's address (env TRUSTED_PROXIES)")
	corsAllowedOrigins := flag.String("cors-allowed-origins", envOrDefault("CORS_ALLOWED_ORIGINS", ""), "comma-separated origins allowed to call the API and open the /ws WebSocket cross-origin, e.g. https://app.example.com, or * for any; empty disables CORS; /login, /refresh and /ui never get CORS headers (env CORS_ALLOWED_ORIGINS)")
	sessionMaxLifetime := flag.String("session-max-lifetime", envOrDefault("SESSION_MAX_LIFETIME", "168h"), "how long a login session lasts at most from sign-in, however often it is refreshed, as a Go duration, e.g. 168h; after it the user signs in again (env SESSION_MAX_LIFETIME)")
	sessionIdleTimeout := flag.String("session-idle-timeout", envOrDefault("SESSION_IDLE_TIMEOUT", "24h"), "how long a login session survives without being refreshed, as a Go duration, e.g. 24h; at most -session-max-lifetime (env SESSION_IDLE_TIMEOUT)")
	syncAllowHTTP := flag.Bool("sync-allow-http", envBool("SYNC_ALLOW_HTTP"), "allow sync remotes with a plain http:// base URL, e.g. on a trusted internal network; by default only https:// is accepted, since every sync request carries a token signed as this server (env SYNC_ALLOW_HTTP)")
	auditLogRetention := flag.String("audit-log-retention", envOrDefault("AUDIT_LOG_RETENTION", "8760h"), "how long audit log entries are kept, as a Go duration, e.g. 8760h for 365 days; older ones are deleted daily; 0 keeps them forever (env AUDIT_LOG_RETENTION)")
	addressServer := addressServerFlags()
	logoutSharing := logoutFlags()
	discovery := discoveryFlags()
	oidcIssuerURL := flag.String("oidc-issuer-url", envOrDefault("OIDC_ISSUER_URL", ""), "OpenID Connect issuer URL, required together with -oidc-client-id, -oidc-client-secret and -oidc-redirect-url: OpenID Connect is the only way to sign in (env OIDC_ISSUER_URL)")
	oidcClientID := flag.String("oidc-client-id", envOrDefault("OIDC_CLIENT_ID", ""), "OpenID Connect client id (env OIDC_CLIENT_ID)")
	oidcClientSecret := flag.String("oidc-client-secret", envOrDefault("OIDC_CLIENT_SECRET", ""), "OpenID Connect client secret (env OIDC_CLIENT_SECRET)")
	oidcRedirectURL := flag.String("oidc-redirect-url", envOrDefault("OIDC_REDIRECT_URL", ""), "OpenID Connect redirect URL, must exactly match what's registered with the provider, e.g. https://tiles.example.com/login/oidc/callback (env OIDC_REDIRECT_URL)")
	oidcAccessTokenAudience := flag.String("oidc-access-token-audience", envOrDefault("OIDC_ACCESS_TOKEN_AUDIENCE", ""), "audience; if set, also accept JWT access tokens from the OpenID Connect login provider and -oidc-access-token-issuers directly as API bearer tokens, provided their aud claim contains it (often a client id or a dedicated API audience) (env OIDC_ACCESS_TOKEN_AUDIENCE)")
	oidcAccessTokenIssuers := flag.String("oidc-access-token-issuers", envOrDefault("OIDC_ACCESS_TOKEN_ISSUERS", ""), "comma-separated issuer URLs whose JWT access tokens are accepted as API bearer tokens in addition to -oidc-issuer-url's; each is discovered via its /.well-known/openid-configuration; requires -oidc-access-token-audience (env OIDC_ACCESS_TOKEN_ISSUERS)")
	logFormat := flag.String("log-format", envOrDefault("LOG_FORMAT", logFormatJSON), "log output format, text or json (env LOG_FORMAT)")
	logLevel := flag.String("log-level", envOrDefault("LOG_LEVEL", "info"), "minimum log level: debug, info, warn or error (env LOG_LEVEL)")
	oidcAdminGroup := flag.String("oidc-admin-group", envOrDefault("OIDC_ADMIN_GROUP", ""), "groups claim value whose members are admins: the group linked to it is given admin on every startup, and membership follows the claim at each login (env OIDC_ADMIN_GROUP)")

	flag.Parse()

	logger, err := newLogger(os.Stderr, *logFormat, *logLevel)
	if err != nil {
		fatal("invalid logging configuration", err)
	}

	// Also routes the log package, used by dependencies, through logger.
	slog.SetDefault(logger)

	subnets, err := parseSubnets(*anonymousAllowedSubnets)
	if err != nil {
		fatal("invalid anonymous-allowed-subnets", err)
	}

	proxies, err := parseSubnets(*trustedProxies)
	if err != nil {
		fatal("invalid trusted-proxies", err)
	}

	archivePerms, err := parseArchivePerms(*archiveFileMode, *archiveDirMode)
	if err != nil {
		fatal("invalid archive permissions", err)
	}

	sessionLifetimes, err := parseSessionLifetimes(*sessionMaxLifetime, *sessionIdleTimeout)
	if err != nil {
		fatal("invalid session lifetimes", err)
	}

	retention, err := parseAuditLogRetention(*auditLogRetention)
	if err != nil {
		fatal("invalid audit log retention", err)
	}

	addressServerConfig, err := addressServer()
	if err != nil {
		fatal("invalid address server configuration", err)
	}

	logoutConfig, err := logoutSharing()
	if err != nil {
		fatal("invalid logout configuration", err)
	}

	discoveryConfig, err := discovery()
	if err != nil {
		fatal("invalid service discovery configuration", err)
	}

	config := ApplicationConfig{
		DataRoot:                *dataRoot,
		ArchivePerms:            archivePerms,
		KeysDir:                 *keysDir,
		DBDSN:                   *dbDSN,
		Port:                    *port,
		InstanceName:            *instanceName,
		JWTSecret:               *jwtSecret,
		AnonymousDisabled:       *anonymousDisabled,
		AnonymousAllowedSubnets: subnets,
		TrustedProxies:          proxies,
		CORSAllowedOrigins:      splitList(*corsAllowedOrigins),
		SessionLifetimes:        sessionLifetimes,
		AuditLogRetention:       retention,
		SyncAllowHTTP:           *syncAllowHTTP,
		AddressServer:           addressServerConfig,
		OIDC: auth.ApplicationOIDCConfig{
			IssuerURL:    *oidcIssuerURL,
			ClientID:     *oidcClientID,
			ClientSecret: *oidcClientSecret,
			RedirectURL:  *oidcRedirectURL,

			AccessTokenAudiences: splitList(*oidcAccessTokenAudience),
			AccessTokenIssuers:   splitList(*oidcAccessTokenIssuers),
			AdminGroup:           strings.TrimSpace(*oidcAdminGroup),
		},
		Logout:    logoutConfig,
		Discovery: discoveryConfig,
	}

	if err := run(&config); err != nil {
		fatal("server failed", err)
	}
}

// addressServerFlags defines the address server flags; the returned function
// reads them once flag.Parse has run.
func addressServerFlags() func() (AddressServerConfig, error) {
	url := flag.String("address-server-url", envOrDefault("ADDRESS_SERVER_URL", ""), "base URL of an address-serv instance, e.g. https://addresses.example.com; enables address autocompletion for geo objects and the per-map switch that pushes a map's geo objects there; empty disables both (env ADDRESS_SERVER_URL)")
	token := flag.String("address-server-token", envOrDefault("ADDRESS_SERVER_TOKEN", ""), "API token (asv_...) this server uses on the address server, required with -address-server-url (env ADDRESS_SERVER_TOKEN)")
	allowHTTP := flag.Bool("address-server-allow-http", envBool("ADDRESS_SERVER_ALLOW_HTTP"), "allow a plain http:// -address-server-url, e.g. on a trusted internal network; by default only https:// is accepted, since every request carries the token (env ADDRESS_SERVER_ALLOW_HTTP)")
	interval := flag.String("address-sync-interval", envOrDefault("ADDRESS_SYNC_INTERVAL", "15m"), "how often every map with address sync enabled is pushed in full, as a Go duration; changes are also pushed as they happen (env ADDRESS_SYNC_INTERVAL)")

	return func() (AddressServerConfig, error) {
		syncInterval, err := time.ParseDuration(*interval)
		if err != nil || syncInterval < time.Minute {
			return AddressServerConfig{}, fmt.Errorf("address-sync-interval %q must be a Go duration of at least 1m", *interval)
		}

		return AddressServerConfig{
			URL:          strings.TrimSpace(*url),
			Token:        strings.TrimSpace(*token),
			AllowHTTP:    *allowHTTP,
			SyncInterval: syncInterval,
		}, nil
	}
}

// Validate requires a token with a URL, and a URL fit to send it to.
// Discovered address servers are checked as they're announced.
func (c AddressServerConfig) Validate() error {
	if c.URL == "" || c.Discover {
		return nil
	}

	if c.Token == "" {
		return errors.New("address-server-token is required with address-server-url")
	}

	if err := httputil.ValidateBaseURL(c.URL, c.AllowHTTP); err != nil {
		return fmt.Errorf("address-server-url: %w", err)
	}

	return nil
}

// startAddressSync returns nil when no address server is configured or to
// be discovered. Otherwise it starts pushing geo objects until ctx is done;
// a discovered address server is used once it has been found.
func startAddressSync(ctx context.Context, config AddressServerConfig, st *store.Store, hub *events.Hub, serverUUID uuid.UUID) *addresssync.Client {
	if config.URL == "" && !config.Discover {
		return nil
	}

	client := addresssync.NewClient(config.URL, config.Token)
	syncer := addresssync.NewSyncer(addresssync.SyncerConfig{
		Store:    st,
		Remote:   client,
		Hub:      hub,
		ServerID: serverUUID,
		Interval: config.SyncInterval,
	})

	go syncer.Run(ctx)

	if config.Discover {
		slog.Info("address server to be found by service discovery")
	} else {
		slog.Info("address server configured", "address_server_url", config.URL)
	}

	return client
}

// healthcheck probes GET /health of the server listening on PORT, without
// reading the rest of the configuration, and returns the exit code: 0 when
// it is up. It is the image's HEALTHCHECK.
func healthcheck(w io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := health.Probe(ctx, ":"+envOrDefault("PORT", "80"), health.LivePath); err != nil {
		_, _ = fmt.Fprintln(w, err)
		return 1
	}

	return 0
}

// ensureServerUUID warns when a legacy non-v7 UUID was replaced: every sync
// remote still knows this instance by the old one and rejects it until
// re-registered.
func ensureServerUUID(keysDir string) (uuid.UUID, error) {
	id, replaced, err := serverid.EnsureServerUUID(keysDir)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("ensure server uuid: %w", err)
	}

	if replaced != uuid.Nil {
		slog.Warn("replaced legacy server uuid with a UUIDv7; on every remote this server syncs from, re-register its public key as an API key under the new id",
			"old_server_uuid", replaced, "server_uuid", id)
	}

	return id, nil
}

// validateConfig rejects a config run can't start with, before it touches
// the keys directory or the database.
func validateConfig(config *ApplicationConfig) error {
	if config.DBDSN == "" {
		return errors.New("db-dsn is required")
	}

	if err := config.OIDC.Validate(); err != nil {
		return err
	}

	if err := config.AddressServer.Validate(); err != nil {
		return err
	}

	if err := config.Discovery.Validate(); err != nil {
		return err
	}

	if config.Discovery.Secret != "" && config.Logout.AMQPURL == "" {
		slog.Warn("-service-discovery-secret is set but -amqp-url is not, so service discovery is off")
	}

	if config.OIDC.AdminGroup == "" {
		slog.Warn("no -oidc-admin-group is set, so no one can become admin through OpenID Connect; only accounts already flagged admin can grant admin")
	}

	return nil
}

// discoversAddressServer reports whether service discovery is to find the
// address server: it is on and no address server is configured.
func (c *ApplicationConfig) discoversAddressServer() bool {
	return c.AddressServer.URL == "" && c.Discovery.Secret != "" && c.Logout.AMQPURL != ""
}

func run(config *ApplicationConfig) error {
	config.AddressServer.Discover = config.discoversAddressServer()

	if err := validateConfig(config); err != nil {
		return err
	}

	secret, err := loadJWTSecret(config.JWTSecret, config.KeysDir)
	if err != nil {
		return err
	}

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

	st, err := initStore(ctx, config)
	if err != nil {
		return err
	}
	defer st.Close()

	// The store and the sync manager both publish through the hub, so it must
	// be set on st before anything else uses st.
	hub := events.NewHub()
	st.SetPublisher(hub)

	go func() {
		if err := tilearchive.EnsureTileIndexes(config.DataRoot, config.ArchivePerms); err != nil {
			slog.Error("failed to backfill tile indexes", "error", err)
		}
	}()

	go func() {
		if err := webserver.BackfillMapVersionBounds(ctx, st, config.DataRoot); err != nil {
			slog.Error("failed to backfill map version bounds", "error", err)
		}
	}()

	go pruneAuditLogs(ctx, st, config.AuditLogRetention)

	syncManager := sync.NewManager(st, config.DataRoot, config.ArchivePerms, serverPrivateKey, serverUUID)
	go syncManager.Start(ctx)

	addressServer := startAddressSync(ctx, config.AddressServer, st, hub, serverUUID)

	if err := startDiscovery(ctx, config, serverUUID, addressServer); err != nil {
		return err
	}

	authn, err := newAuthenticators(ctx, config, st, hub)
	if err != nil {
		return err
	}

	spaHandler, err := spa.Handler(frontend.DistFS)
	if err != nil {
		return fmt.Errorf("build frontend handler: %w", err)
	}

	ready := health.NewReadiness(serverUUID.String(), health.Check{Name: "database", Check: st.Ping})
	status := health.NewStatus(buildinfo.Get(), serverUUID.String()).
		With("instance_name", func(context.Context) any { return config.InstanceName })

	handler := router.New(router.Deps{
		Ready:            ready,
		Status:           status,
		Store:            st,
		JWTSecret:        secret,
		SessionLifetimes: config.SessionLifetimes,
		OIDC:             authn.oidc,
		Logouts:          authn.logouts,
		AccessTokens:     authn.accessTokens,
		SyncManager:      syncManager,
		SyncAllowHTTP:    config.SyncAllowHTTP,
		Hub:              hub,
		AddressServer:    addressServer,
		SPA:              spaHandler,
		ServerUUID:       serverUUID,
		InstanceName:     config.InstanceName,
		DataRoot:         config.DataRoot,
		KeysDir:          config.KeysDir,
		ArchivePerms:     config.ArchivePerms,
		AnonymousTileAccess: webserver.AnonymousTileAccess{
			Disabled:       config.AnonymousDisabled,
			AllowedSubnets: config.AnonymousAllowedSubnets,
			TrustedProxies: config.TrustedProxies,
		},
		TrustedProxies:     config.TrustedProxies,
		CORSAllowedOrigins: config.CORSAllowedOrigins,
	})

	return serve(ctx, newHTTPServer(":"+config.Port, handler), ready, syncManager, hub, config.InstanceName, serverUUID)
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelError),
	}
}

// serve listens until ctx is done, then answers not ready, stops the sync
// workers and the live connections, and shuts the server down.
func serve(
	ctx context.Context,
	srv *http.Server,
	ready *health.Readiness,
	syncManager *sync.Manager,
	hub *events.Hub,
	instanceName string,
	serverUUID uuid.UUID,
) error {
	go func() {
		<-ctx.Done()
		ready.Drain()
		syncManager.Stop()

		// srv.Shutdown doesn't wait for hijacked (WebSocket) connections, so
		// close them explicitly, telling each client the server is going away.
		hub.Close()

		// ctx is done; shutting down must not inherit its cancellation.
		_ = srv.Shutdown(context.WithoutCancel(ctx))
	}()

	slog.Info("tiles listening", "instance_name", instanceName, "server_uuid", serverUUID, "addr", srv.Addr)

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

func initStore(ctx context.Context, config *ApplicationConfig) (*store.Store, error) {
	st, err := store.NewStore(ctx, config.DBDSN)
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}

	if err := st.Migrate(ctx); err != nil {
		st.Close()

		return nil, fmt.Errorf("migrate: %w", err)
	}

	if err := ensureOIDCAdminGroup(ctx, st, config.OIDC.AdminGroup); err != nil {
		st.Close()

		return nil, err
	}

	return st, nil
}

// ensureOIDCAdminGroup runs on every startup so the configuration stays
// authoritative even if the flag was cleared in the UI.
func ensureOIDCAdminGroup(ctx context.Context, st *store.Store, adminGroup string) error {
	if adminGroup == "" {
		return nil
	}

	changed, err := st.EnsureOIDCAdminGroup(ctx, adminGroup)
	if err != nil {
		return err
	}

	if changed {
		slog.Info("granted admin to members of the OIDC admin group", "oidc_group", adminGroup)
	}

	return nil
}

// authenticators are the OIDC login, the back-channel logouts and the
// provider access tokens they revoke.
type authenticators struct {
	oidc         *oidc.Authenticator
	logouts      *logout.Service
	accessTokens auth.AccessTokenAuthenticator
}

func newAuthenticators(ctx context.Context, config *ApplicationConfig, st *store.Store, hub *events.Hub) (authenticators, error) {
	oidcAuth, err := auth.NewOIDCAuthenticator(ctx, config.OIDC)
	if err != nil {
		return authenticators{}, fmt.Errorf("init oidc: %w", err)
	}

	verifier, err := newOIDCVerifier(ctx, config.OIDC)
	if err != nil {
		return authenticators{}, err
	}

	logouts, err := startLogouts(ctx, config.Logout, verifier, st, hub, config.InstanceName)
	if err != nil {
		return authenticators{}, err
	}

	a := authenticators{oidc: oidcAuth, logouts: logouts}

	// Access tokens stay off without an audience to accept them for.
	if len(config.OIDC.AccessTokenAudiences) > 0 {
		issuers := append([]string{config.OIDC.IssuerURL}, config.OIDC.AccessTokenIssuers...)
		accessTokens := oidc.NewAccessTokenAuthenticator(verifier, issuers, st)
		accessTokens.SetRevocations(logouts)
		a.accessTokens = accessTokens
	}

	return a, nil
}

// newOIDCVerifier builds tmd-kit's verifier of the login provider's
// back-channel logout tokens and, with an audience, of the access tokens of
// the login provider and the additional issuers.
func newOIDCVerifier(ctx context.Context, config auth.ApplicationOIDCConfig) (*oidcauth.Verifier, error) {
	opts, err := verifierOptions(config)
	if err != nil {
		return nil, err
	}

	v, err := oidcauth.New(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("init oidc verifier: %w", err)
	}

	return v, nil
}

// verifierOptions maps the OIDC flags onto tmd-kit's verifier, which accepts
// one audience. Without one, the client ID only serves the logout tokens.
func verifierOptions(config auth.ApplicationOIDCConfig) (oidcauth.Options, error) {
	audiences := config.AccessTokenAudiences

	switch {
	case len(audiences) > 1:
		return oidcauth.Options{}, errors.New("oidc-access-token-audience takes a single audience")
	case len(audiences) == 0 && len(config.AccessTokenIssuers) > 0:
		return oidcauth.Options{}, errors.New("oidc-access-token-issuers requires oidc-access-token-audience to be set")
	}

	audience := config.ClientID
	if len(audiences) == 1 {
		audience = audiences[0]
	}

	// The login provider is the verifier's own issuer; tmd-kit refuses an
	// issuer given twice.
	trusted := slices.DeleteFunc(slices.Clone(config.AccessTokenIssuers), func(iss string) bool {
		return iss == config.IssuerURL
	})

	return oidcauth.Options{
		Issuer:         config.IssuerURL,
		Audience:       audience,
		ClientID:       config.ClientID,
		TrustedIssuers: trusted,
	}, nil
}
