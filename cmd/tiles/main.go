// Command tiles serves versioned map tile pyramids and geo objects
// over HTTP, backed by PostgreSQL and protected by JWT-based authentication.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	kitauth "nilswitt.dev/tmd-kit/auth"
	"nilswitt.dev/tmd-kit/buildinfo"
	"nilswitt.dev/tmd-kit/configlog"
	"nilswitt.dev/tmd-kit/health"
	"nilswitt.dev/tmd-kit/instance"
	"nilswitt.dev/tmd-kit/logging"
	"nilswitt.dev/tmd-kit/logout"
	"nilswitt.dev/tmd-kit/offlinepass"
	"nilswitt.dev/tmd-kit/oidcauth"
	"nilswitt.dev/tmd-kit/proxyauth"
	"nilswitt.dev/tmd-kit/serverid"
	"nilswitt.dev/tmd-kit/serverkey"

	"nilswitt.dev/tmd-tiles/frontend"
	"nilswitt.dev/tmd-tiles/internal/config"
	httpdelivery "nilswitt.dev/tmd-tiles/internal/delivery/http"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/spa"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/addresssync"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/kittokens"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/oidc"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/screens"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/sync"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] == health.CommandName {
			os.Exit(health.Command(os.Stderr, "HTTP_ADDR", ":8080"))
		}

		// The flags are gone; ignoring one would start the server with a
		// setting its operator didn't mean.
		fatal("invalid arguments", fmt.Errorf("tiles takes no flags, set environment variables instead; got %q", os.Args[1:]))
	}

	cfg, err := config.Load(".env")
	if err != nil {
		fatal("invalid configuration", err)
	}

	// Also routes the log package, used by dependencies, through the logger.
	slog.SetDefault(logging.New(os.Stderr, cfg.Log))

	if err := run(&cfg); err != nil {
		fatal("server failed", err)
	}
}

func fatal(msg string, err error) {
	slog.Error(msg, "error", err)
	os.Exit(1)
}

// newAddressClient returns nil when no address server is configured or to be
// discovered. A discovered one is used once it has been found.
func newAddressClient(cfg config.Address) *addresssync.Client {
	if cfg.URL == "" && !cfg.Discover {
		return nil
	}

	if cfg.Discover {
		slog.Info("address server to be found by service discovery")
	} else {
		slog.Info("address server configured", "address_url", cfg.URL)
	}

	return addresssync.NewClient(cfg.URL, cfg.Token)
}

// startAddressSync pushes geo objects to the address server, if there is one,
// until ctx is done.
func startAddressSync(ctx context.Context, cfg config.Address, st *postgres.Store, hub *events.Hub, serverUUID uuid.UUID) *addresssync.Client {
	client := newAddressClient(cfg)
	if client == nil {
		return nil
	}

	go addresssync.NewSyncer(addresssync.SyncerConfig{
		Store:    st,
		Remote:   client,
		Hub:      hub,
		ServerID: serverUUID,
		Interval: cfg.SyncInterval,
	}).Run(ctx)

	return client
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

// configUnset describes in the startup log what an unset variable without a
// default stands for.
var configUnset = map[string]string{
	"OIDC_AUDIENCE":            "OIDC_CLIENT_ID",
	"AMQP_URL":                 "back-channel logouts not shared",
	"SERVICE_DISCOVERY_SECRET": "service discovery off",
}

// warnAboutConfig logs the settings that are valid but probably not meant.
func warnAboutConfig(cfg *config.Config) {
	if len(cfg.Renamed) > 0 {
		slog.Warn("ignoring renamed environment variables, set the new names instead", "renamed", cfg.Renamed)
	}

	if cfg.Discovery.Secret != "" && cfg.Logout.AMQPURL == "" {
		slog.Warn("SERVICE_DISCOVERY_SECRET is set but AMQP_URL is not, so service discovery is off")
	}

	if cfg.OIDC.AdminGroup == "" {
		slog.Warn("no ADMIN_GROUP is set, so no one can become admin through OpenID Connect; only accounts already flagged admin can grant admin")
	}
}

func run(cfg *config.Config) error {
	configlog.Log[config.Config](slog.Default(), configUnset)
	warnAboutConfig(cfg)

	removeJWTSecret(cfg.KeysDir)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverPrivateKey, err := serverkey.EnsureLoadPrivateKey(cfg.KeysDir)
	if err != nil {
		return fmt.Errorf("ensure/load server key: %w", err)
	}

	serverUUID, err := ensureServerUUID(cfg.KeysDir)
	if err != nil {
		return err
	}

	st, err := initStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()

	// The store and the sync manager both publish through the hub, so it must
	// be set on st before anything else uses st.
	hub := events.NewHub()
	st.SetPublisher(hub)

	repl, err := openReplication(ctx, cfg, st, hub)
	if err != nil {
		return err
	}

	if err := ensureOIDCAdminGroup(ctx, st, cfg); err != nil {
		return err
	}

	authn, err := newAuthenticators(ctx, cfg, st, hub)
	if err != nil {
		return err
	}

	repl.logouts = authn.logouts

	syncManager := sync.NewManager(st, cfg.DataRoot, cfg.Archives.Perms(), serverPrivateKey, serverUUID)
	addressServer := startBackground(ctx, cfg, repl, syncManager, serverUUID)

	if err := startDiscovery(ctx, cfg, serverUUID, addressServer); err != nil {
		return err
	}

	tokenServices, err := kittokens.NewServices(st.Pool(), st, access.New(st).UserCanViewMapID, slog.Default())
	if err != nil {
		return err
	}

	spaHandler, err := spa.Handler(frontend.DistFS, authn.providerOrigins())
	if err != nil {
		return fmt.Errorf("build frontend handler: %w", err)
	}

	certificates, err := proxyauth.New(cfg.ProxyAuth, cfg.CORSAllowedOrigins)
	if err != nil {
		return fmt.Errorf("client certificates: %w", err)
	}

	screenTokens, err := newScreens(cfg, st)
	if err != nil {
		return err
	}

	ready := health.NewReadiness(serverUUID.String(), health.Check{Name: "database", Check: st.Ping})

	routes := httpdelivery.New(httpdelivery.Deps{
		Ready:          ready,
		Status:         newStatus(cfg, serverUUID, repl),
		Store:          st,
		UIConfig:       uiConfig(cfg.OIDC),
		Logouts:        authn.logouts,
		AccessTokens:   authn.accessTokens,
		APITokens:      kittokens.NewAPITokens(tokenServices.API, st),
		MCPTokens:      kittokens.NewMCPTokens(tokenServices.MCP, st),
		Tokens:         tokenServices,
		TokenLimits:    cfg.Tokens,
		AuthFailures:   kitauth.NewFailureLimiter(cfg.AuthFailures, cfg.ProxyAuth.TrustedProxies.ClientAddr),
		Screens:        screenTokens,
		AdminGroup:     cfg.OIDC.AdminGroup,
		Replica:        repl.node.Handler(),
		ReadOnly:       repl.node.ReadOnly(),
		SyncManager:    syncManager,
		SyncAllowHTTP:  cfg.SyncAllowHTTP,
		Hub:            hub,
		AddressServer:  addressServer,
		SPA:            spaHandler,
		ServerUUID:     serverUUID,
		InstanceName:   cfg.InstanceName,
		DataRoot:       cfg.DataRoot,
		KeysDir:        cfg.KeysDir,
		ArchivePerms:   cfg.Archives.Perms(),
		MaxUploadBytes: cfg.MaxUploadBytes,
		AnonymousTileAccess: handler.AnonymousTileAccess{
			Disabled:       cfg.Anonymous.Disabled,
			AllowedSubnets: cfg.Anonymous.AllowedSubnets,
			TrustedProxies: cfg.TrustedProxies,
		},
		TrustedProxies:     cfg.TrustedProxies,
		Certificates:       certificates,
		CertificateEmails:  cfg.ProxyAuth.Match == proxyauth.MatchEmail,
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
	})

	return serve(ctx, newHTTPServer(cfg.HTTPAddr, routes), ready, syncManager, hub, cfg.InstanceName, serverUUID)
}

func newStatus(cfg *config.Config, serverUUID uuid.UUID, repl *replication) *health.Status {
	status := health.NewStatus(buildinfo.Get(), serverUUID.String()).
		With("instance_name", func(context.Context) any { return cfg.InstanceName }).
		With("replica", repl.node.StatusFields)

	if repl.files != nil {
		status = status.With("versions_missing", repl.files.Missing)
	}

	return status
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

func initStore(ctx context.Context, cfg *config.Config) (*postgres.Store, error) {
	st, err := postgres.NewStore(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}

	if err := st.Migrate(ctx); err != nil {
		st.Close()

		return nil, fmt.Errorf("migrate: %w", err)
	}

	return st, nil
}

// ensureOIDCAdminGroup runs on every startup so the configuration stays
// authoritative even if the flag was cleared in the UI.
func ensureOIDCAdminGroup(ctx context.Context, st *postgres.Store, cfg *config.Config) error {
	adminGroup := cfg.OIDC.AdminGroup
	// The groups of a cache are the cloud's.
	if adminGroup == "" || cfg.Instance.ReadOnly() {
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

// authenticators are the back-channel logouts and the provider access
// tokens they revoke.
type authenticators struct {
	logouts      *logout.Service
	accessTokens auth.AccessTokenAuthenticator
	// endpoints are the provider's, as discovered at startup.
	endpoints oidcauth.Endpoints
}

// providerOrigins are where the web UI fetches the discovery document from
// and redeems and renews its tokens: the SPA's CSP must let it connect there.
// The authorization and end-session endpoints are navigations, not fetches.
func (a authenticators) providerOrigins() []string {
	return spa.Origins(a.endpoints.Issuer, a.endpoints.TokenEndpoint, a.endpoints.UserinfoEndpoint)
}

func newAuthenticators(ctx context.Context, cfg *config.Config, st *postgres.Store, hub *events.Hub) (authenticators, error) {
	discoveryCtx, cancel := context.WithTimeout(ctx, cfg.OIDC.DiscoveryTimeout)
	defer cancel()

	verifier, err := oidcauth.New(discoveryCtx, cfg.OIDC.Options())
	if err != nil {
		return authenticators{}, fmt.Errorf("init oidc verifier: %w", err)
	}

	logouts, err := startLogouts(ctx, cfg, verifier, st, hub)
	if err != nil {
		return authenticators{}, err
	}

	accessTokens, err := newAccessTokens(cfg, verifier, st)
	if err != nil {
		return authenticators{}, err
	}

	accessTokens.SetRevocations(logouts)

	return authenticators{logouts: logouts, accessTokens: accessTokens, endpoints: verifier.Endpoints()}, nil
}

// newAccessTokens accepts the provider's access tokens, and at a cache the
// cloud's offline passes.
func newAccessTokens(cfg *config.Config, verifier *oidcauth.Verifier, st *postgres.Store) (*oidc.AccessTokenAuthenticator, error) {
	issuers, groupsClaim := cfg.OIDC.Issuers(), cfg.OIDC.Options().GroupsClaim

	if !cfg.Instance.ReadOnly() {
		return oidc.NewAccessTokenAuthenticator(verifier, issuers, groupsClaim, st), nil
	}

	passes, err := instance.NewTokenVerifier(&cfg.Instance, verifier)
	if err != nil {
		return nil, err //nolint:wrapcheck // names the variable
	}

	return oidc.NewAccessTokenAuthenticator(passes, append(issuers, offlinepass.TokenIssuer), groupsClaim, oidc.ReadOnlyAccounts{Accounts: st}), nil
}

// newScreens returns nil, not a nil *screens.Authenticator, without
// SCREEN_KEYS_URL.
func newScreens(cfg *config.Config, st *postgres.Store) (auth.ScreenAuthenticator, error) {
	if cfg.ScreenKeysURL == "" {
		return nil, nil //nolint:nilnil // no screens is not an error
	}

	return screens.New(cfg.ScreenKeysURL, st) //nolint:wrapcheck // says what it is about
}

// uiConfig is the public client the web UI signs in with.
func uiConfig(o config.OIDC) handler.UIConfig {
	return handler.UIConfig{OIDC: handler.UIOIDCConfig{
		Issuer: o.Issuer, ClientID: o.ClientID, Scope: strings.Join(o.Scopes, " "),
	}}
}

// removeJWTSecret deletes the login token secret earlier versions generated
// in keysDir: login tokens are gone.
func removeJWTSecret(keysDir string) {
	path := filepath.Join(keysDir, "jwt.secret")

	switch err := os.Remove(path); {
	case err == nil:
		slog.Info("removed the login token secret, which is no longer used", "path", path)
	case !errors.Is(err, fs.ErrNotExist):
		slog.Warn("failed to remove the login token secret, which is no longer used", "path", path, "error", err)
	}
}
