// Package config loads the tile server's configuration from environment
// variables (and an optional .env file), the only way to configure it.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
	"nilswitt.dev/tmd-kit/logging"
	"nilswitt.dev/tmd-kit/oidcauth"
	"nilswitt.dev/tmd-kit/servicebus"

	"nilswitt.dev/tmd-tiles/internal/httputil"
	"nilswitt.dev/tmd-tiles/internal/store"
	"nilswitt.dev/tmd-tiles/internal/tilearchive"
)

// Config is the tile server's configuration.
type Config struct {
	// Port is the bare port the server listens on, on every interface.
	Port         string `env:"PORT"          envDefault:"80"`
	DatabaseURL  string `env:"DATABASE_URL,required,notEmpty"`
	DataRoot     string `env:"DATA_ROOT"     envDefault:"./data/overlays"`
	KeysDir      string `env:"KEYS_DIR"      envDefault:"./data/keys"`
	InstanceName string `env:"INSTANCE_NAME"`
	// JWTSecret signs the login JWTs; empty generates one in KeysDir.
	JWTSecret string `env:"JWT_SECRET"`

	// Log is LOG_LEVEL and LOG_FORMAT.
	Log       logging.Config
	Archives  Archives
	Anonymous Anonymous
	// TrustedProxies are the proxies whose X-Forwarded-For/X-Real-IP headers
	// are believed; empty trusts none.
	TrustedProxies Subnets `env:"TRUSTED_PROXIES"`
	// CORSAllowedOrigins may contain "*"; empty disables CORS.
	CORSAllowedOrigins []string `env:"CORS_ALLOWED_ORIGINS" envSeparator:","`
	Sessions           Sessions
	// SyncAllowHTTP lets sync remotes use a plain http:// base URL.
	SyncAllowHTTP bool `env:"SYNC_ALLOW_HTTP"`
	// AuditLogRetention is how long audit log entries are kept; 0 keeps them
	// forever.
	AuditLogRetention time.Duration `env:"AUDIT_LOG_RETENTION" envDefault:"8760h"`

	OIDC          OIDC
	Logout        Logout
	Discovery     Discovery
	AddressServer AddressServer
}

// Archives sets the permissions of the pre-built version archives in
// <DATA_ROOT>/archives, applied at startup.
type Archives struct {
	FileMode FileMode `env:"ARCHIVE_FILE_MODE" envDefault:"0600"`
	DirMode  FileMode `env:"ARCHIVE_DIR_MODE"  envDefault:"0750"`
}

// Perms returns the modes in tilearchive's terms.
func (a Archives) Perms() tilearchive.ArchivePerms {
	return tilearchive.ArchivePerms{File: fs.FileMode(a.FileMode), Dir: fs.FileMode(a.DirMode)}
}

// Anonymous limits anonymous tile access.
type Anonymous struct {
	// Disabled overrides every map's AnonymousAllowed flag.
	Disabled bool `env:"ANONYMOUS_DISABLED"`
	// AllowedSubnets limits anonymous access to these subnets; empty means
	// unrestricted.
	AllowedSubnets Subnets `env:"ANONYMOUS_ALLOWED_SUBNETS"`
}

// Sessions bounds the login sessions OIDC login starts.
type Sessions struct {
	MaxLifetime time.Duration `env:"SESSION_MAX_LIFETIME" envDefault:"168h"`
	IdleTimeout time.Duration `env:"SESSION_IDLE_TIMEOUT" envDefault:"24h"`
}

// Lifetimes returns the bounds in the store's terms.
func (s Sessions) Lifetimes() store.SessionLifetimes {
	return store.SessionLifetimes{Max: s.MaxLifetime, Idle: s.IdleTimeout}
}

// OIDC configures the OpenID Connect login, the only way to sign in
// interactively, and the provider access tokens accepted as bearer tokens.
type OIDC struct {
	IssuerURL    string `env:"OIDC_ISSUER_URL,required,notEmpty"`
	ClientID     string `env:"OIDC_CLIENT_ID,required,notEmpty"`
	ClientSecret string `env:"OIDC_CLIENT_SECRET,required,notEmpty"`
	// RedirectURL must exactly match what the provider has registered.
	RedirectURL string `env:"OIDC_REDIRECT_URL,required,notEmpty"`

	// AccessTokenAudience, if set, accepts the access tokens of the login
	// provider and of AccessTokenIssuers that carry it as bearer tokens.
	AccessTokenAudience string   `env:"OIDC_ACCESS_TOKEN_AUDIENCE"`
	AccessTokenIssuers  []string `env:"OIDC_ACCESS_TOKEN_ISSUERS"  envSeparator:","`

	// AdminGroup, if set, is a "groups" claim value whose members are admins:
	// the linked group is given admin on startup, and login re-syncs who is
	// in it.
	AdminGroup string `env:"OIDC_ADMIN_GROUP"`
}

// AcceptsAccessTokens reports whether provider access tokens are bearer
// tokens here.
func (o OIDC) AcceptsAccessTokens() bool { return o.AccessTokenAudience != "" }

// VerifierOptions maps the settings onto tmd-kit's verifier. Without an
// access-token audience, the client ID only serves the back-channel logout
// tokens.
func (o OIDC) VerifierOptions() oidcauth.Options {
	audience := o.ClientID
	if o.AcceptsAccessTokens() {
		audience = o.AccessTokenAudience
	}

	return oidcauth.Options{
		Issuer:         o.IssuerURL,
		Audience:       audience,
		ClientID:       o.ClientID,
		TrustedIssuers: o.AccessTokenIssuers,
	}
}

// Logout shares OpenID Connect back-channel logouts with the other services
// over RabbitMQ. An empty AMQPURL keeps them to this server.
type Logout struct {
	AMQPURL  string `env:"AMQP_URL"`
	Exchange string `env:"AMQP_LOGOUT_EXCHANGE" envDefault:"oidc.logout"`
	Queue    string `env:"AMQP_LOGOUT_QUEUE"    envDefault:"oidc.logout.tiles"`
	// Retention is how long a logout is remembered: longer than the
	// provider's access tokens live.
	Retention time.Duration `env:"OIDC_LOGOUT_RETENTION" envDefault:"24h"`
}

// Discovery lets this server announce itself over the message broker
// (AMQP_URL) and find the address server there, with a token it hands out.
// An empty Secret turns it off.
type Discovery struct {
	// Secret is shared by every service; messages not signed with it are
	// ignored.
	Secret string `env:"SERVICE_DISCOVERY_SECRET"`
	// URL is where the other services reach this server.
	URL              string        `env:"SERVICE_URL"`
	AnnounceInterval time.Duration `env:"SERVICE_ANNOUNCE_INTERVAL" envDefault:"1m"`
}

// AddressServer connects to an address-serv instance for address search and
// per-map geo object sync. An empty URL turns both off unless service
// discovery finds one.
type AddressServer struct {
	URL       string `env:"ADDRESS_SERVER_URL"`
	Token     string `env:"ADDRESS_SERVER_TOKEN"`
	AllowHTTP bool   `env:"ADDRESS_SERVER_ALLOW_HTTP"`
	// SyncInterval is how often every map is pushed in full.
	SyncInterval time.Duration `env:"ADDRESS_SYNC_INTERVAL" envDefault:"15m"`
	// Discover is set by Load: service discovery finds the address server
	// and its token, since no URL is configured.
	Discover bool `env:"-"`
}

// Load reads the configuration from the environment and validates it. An
// envFile that exists (".env" for local development) fills in the variables
// the environment doesn't set.
func Load(envFile string) (Config, error) {
	if envFile != "" {
		if err := godotenv.Load(envFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("load %s: %w", envFile, err)
		}
	}

	return load(env.ToMap(os.Environ()))
}

// load reads the configuration from environ, so tests needn't touch the
// process environment.
func load(environ map[string]string) (Config, error) {
	c, err := env.ParseAsWithOptions[Config](env.Options{Environment: environ})
	if err != nil {
		return Config{}, fmt.Errorf("parse environment: %w", err)
	}

	c.normalize()

	if err := c.Validate(); err != nil {
		return Config{}, err
	}

	return c, nil
}

func (c *Config) normalize() {
	c.CORSAllowedOrigins = trimList(c.CORSAllowedOrigins)
	c.OIDC.AccessTokenAudience = strings.TrimSpace(c.OIDC.AccessTokenAudience)
	c.OIDC.AdminGroup = strings.TrimSpace(c.OIDC.AdminGroup)
	// The login provider is the verifier's own issuer; tmd-kit refuses an
	// issuer given twice.
	c.OIDC.AccessTokenIssuers = slices.DeleteFunc(trimList(c.OIDC.AccessTokenIssuers), func(iss string) bool {
		return iss == c.OIDC.IssuerURL
	})
	c.Logout.AMQPURL = strings.TrimSpace(c.Logout.AMQPURL)
	c.Logout.Exchange = strings.TrimSpace(c.Logout.Exchange)
	c.Logout.Queue = strings.TrimSpace(c.Logout.Queue)
	c.Discovery.Secret = strings.TrimSpace(c.Discovery.Secret)
	c.Discovery.URL = strings.TrimSpace(c.Discovery.URL)
	c.AddressServer.URL = strings.TrimSpace(c.AddressServer.URL)
	c.AddressServer.Token = strings.TrimSpace(c.AddressServer.Token)
	c.AddressServer.Discover = c.AddressServer.URL == "" && c.Discovery.Secret != "" && c.Logout.AMQPURL != ""
}

// Validate rejects a configuration the server can't start with, before it
// touches the keys directory or the database.
func (c *Config) Validate() error {
	if c.AuditLogRetention < 0 {
		return fmt.Errorf("AUDIT_LOG_RETENTION %s is negative", c.AuditLogRetention)
	}

	if err := c.Sessions.Lifetimes().Validate(); err != nil {
		return fmt.Errorf("SESSION_MAX_LIFETIME, SESSION_IDLE_TIMEOUT: %w", err)
	}

	for _, validate := range []func() error{c.OIDC.validate, c.Logout.validate, c.Discovery.validate, c.AddressServer.validate} {
		if err := validate(); err != nil {
			return err
		}
	}

	return nil
}

func (o OIDC) validate() error {
	if strings.Contains(o.AccessTokenAudience, ",") {
		return errors.New("OIDC_ACCESS_TOKEN_AUDIENCE takes a single audience")
	}

	if !o.AcceptsAccessTokens() && len(o.AccessTokenIssuers) > 0 {
		return errors.New("OIDC_ACCESS_TOKEN_ISSUERS requires OIDC_ACCESS_TOKEN_AUDIENCE to be set")
	}

	return nil
}

func (l Logout) validate() error {
	if l.Retention <= 0 {
		return fmt.Errorf("OIDC_LOGOUT_RETENTION %s must be positive", l.Retention)
	}

	if l.AMQPURL == "" {
		return nil
	}

	if !strings.HasPrefix(l.AMQPURL, "amqp://") && !strings.HasPrefix(l.AMQPURL, "amqps://") {
		return errors.New("AMQP_URL must start with amqp:// or amqps://")
	}

	if l.Exchange == "" || l.Queue == "" {
		return errors.New("AMQP_LOGOUT_EXCHANGE and AMQP_LOGOUT_QUEUE must not be empty")
	}

	return nil
}

func (d Discovery) validate() error {
	if d.AnnounceInterval < time.Second {
		return fmt.Errorf("SERVICE_ANNOUNCE_INTERVAL %s must be at least 1s", d.AnnounceInterval)
	}

	if d.Secret == "" {
		return nil
	}

	if len(d.Secret) < servicebus.MinSecretLen {
		return fmt.Errorf("SERVICE_DISCOVERY_SECRET must be at least %d bytes", servicebus.MinSecretLen)
	}

	if d.URL == "" {
		return errors.New("SERVICE_URL is required with SERVICE_DISCOVERY_SECRET")
	}

	if err := httputil.ValidateBaseURL(d.URL, true); err != nil {
		return fmt.Errorf("SERVICE_URL: %w", err)
	}

	return nil
}

// validate requires a token with a URL, and a URL fit to send it to.
// Discovered address servers are checked as they're announced.
func (a AddressServer) validate() error {
	if a.SyncInterval < time.Minute {
		return fmt.Errorf("ADDRESS_SYNC_INTERVAL %s must be at least 1m", a.SyncInterval)
	}

	if a.URL == "" {
		return nil
	}

	if a.Token == "" {
		return errors.New("ADDRESS_SERVER_TOKEN is required with ADDRESS_SERVER_URL")
	}

	if err := httputil.ValidateBaseURL(a.URL, a.AllowHTTP); err != nil {
		return fmt.Errorf("ADDRESS_SERVER_URL: %w", err)
	}

	return nil
}

// FileMode is an octal permission: 0644, 644 or 0o644. Setuid, setgid and
// the sticky bit are rejected: they have no business on archive files.
type FileMode fs.FileMode

// UnmarshalText implements encoding.TextUnmarshaler.
func (m *FileMode) UnmarshalText(text []byte) error {
	raw := string(text)
	digits := strings.TrimPrefix(strings.TrimSpace(raw), "0o")

	mode, err := strconv.ParseUint(digits, 8, 32)
	if err != nil {
		return fmt.Errorf("invalid octal mode %q", raw)
	}

	if mode&^uint64(fs.ModePerm) != 0 {
		return fmt.Errorf("mode %q has bits outside %#o", raw, fs.ModePerm)
	}

	*m = FileMode(mode)

	return nil
}

// Subnets is a comma-separated list of CIDR subnets. A bare IP is a
// single-host subnet, since a list of trusted proxies is often just their
// addresses.
type Subnets []*net.IPNet

// UnmarshalText implements encoding.TextUnmarshaler.
func (s *Subnets) UnmarshalText(text []byte) error {
	var subnets Subnets

	for entry := range strings.SplitSeq(string(text), ",") {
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
			return fmt.Errorf("invalid CIDR %q: %w", entry, err)
		}

		subnets = append(subnets, subnet)
	}

	*s = subnets

	return nil
}

func trimList(items []string) []string {
	var out []string

	for _, it := range items {
		if it = strings.TrimSpace(it); it != "" {
			out = append(out, it)
		}
	}

	return out
}
