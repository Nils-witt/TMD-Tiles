// Package config loads the tile server's configuration from environment
// variables (and an optional .env file), the only way to configure it.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
	"nilswitt.dev/tmd-kit/auth"
	"nilswitt.dev/tmd-kit/instance"
	"nilswitt.dev/tmd-kit/logging"
	"nilswitt.dev/tmd-kit/logout"
	"nilswitt.dev/tmd-kit/oidcauth"
	"nilswitt.dev/tmd-kit/proxyauth"
	"nilswitt.dev/tmd-kit/servicebus"
	"nilswitt.dev/tmd-kit/tokens/tokenhttp"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

// Config is the tile server's configuration.
type Config struct {
	// HTTPAddr is the listen address, host:port; an empty host listens on
	// every interface.
	HTTPAddr     string `env:"HTTP_ADDR"     envDefault:":8080"`
	DatabaseURL  string `env:"DATABASE_URL,required,notEmpty"`
	DataRoot     string `env:"DATA_ROOT"     envDefault:"./data/overlays"`
	KeysDir      string `env:"KEYS_DIR"      envDefault:"./data/keys"`
	InstanceName string `env:"INSTANCE_NAME"`

	// Log is LOG_LEVEL and LOG_FORMAT.
	Log logging.Config
	// MaxUploadBytes caps an uploaded tile archive, sent whole or in chunks.
	MaxUploadBytes int64 `env:"MAX_UPLOAD_BYTES" envDefault:"5368709120"`

	Archives  Archives
	Anonymous Anonymous
	// TrustedProxies are the proxies whose X-Forwarded-For/X-Real-IP headers
	// are believed; empty trusts none.
	TrustedProxies Subnets `env:"TRUSTED_PROXIES"`
	// ProxyAuth accepts the client certificates an mTLS proxy verified,
	// read-only. It reads the same TRUSTED_PROXIES.
	ProxyAuth proxyauth.Config
	// CORSAllowedOrigins may contain "*"; empty disables CORS.
	CORSAllowedOrigins []string `env:"CORS_ALLOWED_ORIGINS" envSeparator:","`
	// ScreenKeysURL is the URL of Universam's API, whose screens may load the
	// maps an operator sent them. Empty accepts no screens.
	ScreenKeysURL string `env:"SCREEN_KEYS_URL"`
	// SyncAllowHTTP lets sync remotes use a plain http:// base URL.
	SyncAllowHTTP bool `env:"SYNC_ALLOW_HTTP"`
	// AuditLogRetention is how long audit log entries are kept; 0 keeps them
	// forever.
	AuditLogRetention time.Duration `env:"AUDIT_LOG_RETENTION" envDefault:"8760h"`

	// AuthFailures is RATE_LIMIT_AUTH_FAILURES_PER_MINUTE: how many
	// credentials a client address can try.
	AuthFailures auth.FailureConfig
	// Tokens limits the static tokens users issue (TOKEN_*).
	Tokens tokenhttp.Config

	OIDC      OIDC
	Logout    Logout
	Discovery Discovery
	Address   Address

	// Instance is this server's part in a stack with read-only caches.
	Instance instance.Config
	// ReplicaFilesMinRate is the KiB per second below which a cache pauses
	// getting tiles; 0 never pauses.
	ReplicaFilesMinRate int64 `env:"REPLICA_FILES_MIN_RATE" envDefault:"128"`

	// Renamed lists the variables of earlier versions that are still set,
	// each with its new name. They are not read.
	Renamed []string `env:"-"`
}

// renamedVars are the variables earlier versions read, with what replaced
// them. They're optional, so a deployment that still sets one would otherwise
// run on the defaults without a word.
var renamedVars = map[string]string{ //nolint:gosec // G101: variable names, not credentials
	"PORT":                       "HTTP_ADDR",
	"ADDRESS_SERVER_URL":         "ADDRESS_URL",
	"ADDRESS_SERVER_TOKEN":       "ADDRESS_TOKEN",
	"ADDRESS_SERVER_ALLOW_HTTP":  "ADDRESS_ALLOW_HTTP",
	"OIDC_ISSUER_URL":            "OIDC_ISSUER",
	"OIDC_ACCESS_TOKEN_AUDIENCE": "OIDC_AUDIENCE",
	"OIDC_ACCESS_TOKEN_ISSUERS":  "OIDC_TRUSTED_ISSUERS or OIDC_READONLY_ISSUERS",
	"OIDC_ADMIN_GROUP":           "ADMIN_GROUP",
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

// OIDC configures the identity provider: the public client the web UI signs
// in with (authorization code flow with PKCE), and the access tokens
// accepted as bearer tokens, with tmd-kit's variable names.
type OIDC struct {
	oidcauth.Config

	// Scopes are what the web UI asks for. offline_access gets the refresh
	// token it renews its session with.
	Scopes []string `env:"OIDC_SCOPES" envSeparator:" " envDefault:"openid profile email offline_access"`
	// AdminGroup, if set, is a groups claim value whose members are admins:
	// the linked group is given admin on startup, and each token re-syncs who
	// is in it.
	AdminGroup string `env:"ADMIN_GROUP"`
}

// Issuers are every issuer whose access tokens are accepted.
func (o OIDC) Issuers() []string {
	return slices.Concat([]string{o.Issuer}, o.TrustedIssuers, o.ReadOnlyIssuers)
}

// Logout shares OpenID Connect back-channel logouts with the other services
// over RabbitMQ. An empty AMQPURL keeps them to this server.
type Logout struct {
	AMQPURL  string `env:"AMQP_URL"`
	Exchange string `env:"AMQP_LOGOUT_EXCHANGE" envDefault:"oidc.logout"`
	Queue    string `env:"AMQP_LOGOUT_QUEUE"    envDefault:"oidc.logout.tiles"`
	// Retention is how long a logout is remembered: longer than the
	// access tokens and offline passes it revokes live.
	Retention time.Duration `env:"OIDC_LOGOUT_RETENTION" envDefault:"48h"`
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

// Address connects to an address-serv instance for address search and
// per-map geo object sync. An empty URL turns both off unless service
// discovery finds one.
type Address struct {
	URL   string `env:"ADDRESS_URL"`
	Token string `env:"ADDRESS_TOKEN"`
	// AllowHTTP accepts a plain http:// URL, configured or announced: the
	// token then travels in the clear.
	AllowHTTP bool `env:"ADDRESS_ALLOW_HTTP"`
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
	c.Renamed = renamedIn(environ)

	if err := c.Validate(); err != nil {
		return Config{}, err
	}

	return c, nil
}

func (c *Config) normalize() {
	c.HTTPAddr = strings.TrimSpace(c.HTTPAddr)
	c.CORSAllowedOrigins = trimList(c.CORSAllowedOrigins)
	c.ScreenKeysURL = strings.TrimSpace(c.ScreenKeysURL)
	c.OIDC.Audience = strings.TrimSpace(c.OIDC.Audience)
	c.OIDC.AdminGroup = strings.TrimSpace(c.OIDC.AdminGroup)
	c.OIDC.Scopes = trimList(c.OIDC.Scopes)
	// The provider is the verifier's own issuer; tmd-kit refuses an issuer
	// given twice.
	c.OIDC.TrustedIssuers = slices.DeleteFunc(trimList(c.OIDC.TrustedIssuers), func(iss string) bool {
		return iss == c.OIDC.Issuer
	})
	c.OIDC.ReadOnlyIssuers = trimList(c.OIDC.ReadOnlyIssuers)
	c.Logout.AMQPURL = strings.TrimSpace(c.Logout.AMQPURL)
	c.Logout.Exchange = strings.TrimSpace(c.Logout.Exchange)
	c.Logout.Queue = strings.TrimSpace(c.Logout.Queue)
	c.Discovery.Secret = strings.TrimSpace(c.Discovery.Secret)
	c.Discovery.URL = strings.TrimSpace(c.Discovery.URL)
	c.Address.URL = strings.TrimSpace(c.Address.URL)
	c.Address.Token = strings.TrimSpace(c.Address.Token)
	c.Address.Discover = c.Address.URL == "" && c.Discovery.Secret != "" && c.Logout.AMQPURL != ""
}

// Validate rejects a configuration the server can't start with, before it
// touches the keys directory or the database.
func (c *Config) Validate() error {
	// A bare port is what the old PORT took.
	if _, _, err := net.SplitHostPort(c.HTTPAddr); err != nil {
		return fmt.Errorf("HTTP_ADDR %q must be host:port, e.g. :8080: %w", c.HTTPAddr, err)
	}

	if c.AuditLogRetention < 0 {
		return fmt.Errorf("AUDIT_LOG_RETENTION %s is negative", c.AuditLogRetention)
	}

	// An archive over the extraction limit would only fail once all of it was
	// uploaded.
	if c.MaxUploadBytes <= 0 || c.MaxUploadBytes > tilearchive.MaxExtractedSize {
		return fmt.Errorf("MAX_UPLOAD_BYTES %d must be between 1 and %d", c.MaxUploadBytes, tilearchive.MaxExtractedSize)
	}

	if c.ReplicaFilesMinRate < 0 {
		return fmt.Errorf("REPLICA_FILES_MIN_RATE %d is negative", c.ReplicaFilesMinRate)
	}

	if c.ScreenKeysURL != "" {
		// http:// is allowed: in a stack the API is reached on its own network.
		if err := domain.ValidateBaseURL(c.ScreenKeysURL, true); err != nil {
			return fmt.Errorf("SCREEN_KEYS_URL: %w", err)
		}
	}

	for _, validate := range []func() error{
		c.ProxyAuth.Validate, c.OIDC.Validate, c.OIDC.validate, c.Logout.validate, c.validateRetention, c.AuthFailures.Validate, c.Tokens.Validate,
		c.Discovery.validate, c.Address.validate, c.Instance.Validate,
	} {
		if err := validate(); err != nil {
			return err
		}
	}

	// A cache must start without the provider. The keys directory is as
	// private as the cached documents need to be.
	if c.Instance.ReadOnly() && c.OIDC.CacheDir == "" {
		c.OIDC.CacheDir = filepath.Join(c.KeysDir, "oidc")
	}

	return nil
}

// validateRetention checks that logouts outlast the access tokens.
func (c *Config) validateRetention() error {
	return logout.CheckRetention(c.Logout.Retention, c.OIDC.MaxTokenLifetime)
}

func (o OIDC) validate() error {
	if strings.ContainsAny(o.Audience, ", ") {
		return errors.New("OIDC_AUDIENCE takes a single audience")
	}

	for _, iss := range o.ReadOnlyIssuers {
		if iss == o.Issuer || slices.Contains(o.TrustedIssuers, iss) {
			return fmt.Errorf("OIDC_READONLY_ISSUERS: %s is also a full-access issuer", iss)
		}
	}

	if len(o.Scopes) == 0 {
		return errors.New("OIDC_SCOPES must not be empty")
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

	if err := domain.ValidateBaseURL(d.URL, true); err != nil {
		return fmt.Errorf("SERVICE_URL: %w", err)
	}

	return nil
}

// validate requires a token with a URL, and a URL fit to send it to.
// Discovered address servers are checked as they're announced.
func (a Address) validate() error {
	if a.SyncInterval < time.Minute {
		return fmt.Errorf("ADDRESS_SYNC_INTERVAL %s must be at least 1m", a.SyncInterval)
	}

	if a.URL == "" {
		return nil
	}

	if a.Token == "" {
		return errors.New("ADDRESS_TOKEN is required with ADDRESS_URL")
	}

	if err := domain.ValidateBaseURL(a.URL, a.AllowHTTP); err != nil {
		return fmt.Errorf("ADDRESS_URL: %w", err)
	}

	return nil
}

func renamedIn(environ map[string]string) []string {
	var found []string

	for old, now := range renamedVars {
		if _, ok := environ[old]; ok {
			found = append(found, old+" (now "+now+")")
		}
	}

	slices.Sort(found)

	return found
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
