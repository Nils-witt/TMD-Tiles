package config

import (
	"io/fs"
	"maps"
	"net"
	"strings"
	"testing"
	"time"

	"nilswitt.dev/tmd-tiles/internal/store"
)

// testSecret is just long enough for service discovery.
var testSecret = strings.Repeat("s", 32)

const (
	keyDiscoverySecret = "SERVICE_DISCOVERY_SECRET"
	keyServiceURL      = "SERVICE_URL"
	keyAddressURL      = "ADDRESS_SERVER_URL"
	keyAddressToken    = "ADDRESS_SERVER_TOKEN"
	keyAMQPURL         = "AMQP_URL"
	tilesURL           = "http://tiles:80"
	keyIssuers         = "OIDC_ACCESS_TOKEN_ISSUERS"
	clientID           = "tiles"
)

// minimal is the smallest environment the server starts with.
func minimal() map[string]string {
	return map[string]string{
		"DATABASE_URL":       "postgres://db:5432/tiles",
		"OIDC_ISSUER_URL":    "https://idp.example.com/application/o/tiles/",
		"OIDC_CLIENT_ID":     clientID,
		"OIDC_CLIENT_SECRET": "secret",
		"OIDC_REDIRECT_URL":  "https://tiles.example.com/login/oidc/callback",
	}
}

func with(overrides map[string]string) map[string]string {
	environ := minimal()
	maps.Copy(environ, overrides)

	return environ
}

func without(key string) map[string]string {
	environ := minimal()
	delete(environ, key)

	return environ
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	c, err := load(minimal())
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if c.Port != "80" || c.DataRoot != "./data/overlays" || c.KeysDir != "./data/keys" {
		t.Errorf("port, data root, keys dir = %q, %q, %q", c.Port, c.DataRoot, c.KeysDir)
	}

	if c.Sessions.Lifetimes() != store.DefaultSessionLifetimes {
		t.Errorf("session lifetimes = %+v, want %+v", c.Sessions.Lifetimes(), store.DefaultSessionLifetimes)
	}

	if c.Archives.FileMode != 0o600 || c.Archives.DirMode != 0o750 {
		t.Errorf("archive modes = %#o, %#o, want 0600, 0750", c.Archives.FileMode, c.Archives.DirMode)
	}

	if c.AuditLogRetention != 365*24*time.Hour || c.Logout.Retention != 24*time.Hour || c.AddressServer.SyncInterval != 15*time.Minute {
		t.Errorf("retentions and intervals = %s, %s, %s", c.AuditLogRetention, c.Logout.Retention, c.AddressServer.SyncInterval)
	}

	if c.Logout.Exchange != "oidc.logout" || c.Logout.Queue != "oidc.logout.tiles" || c.Discovery.AnnounceInterval != time.Minute {
		t.Errorf("logout exchange, queue, announce interval = %q, %q, %s", c.Logout.Exchange, c.Logout.Queue, c.Discovery.AnnounceInterval)
	}

	if c.OIDC.AcceptsAccessTokens() || c.AddressServer.Discover {
		t.Error("access tokens and address discovery must be off by default")
	}
}

func TestLoadRejects(t *testing.T) {
	t.Parallel()

	// A parse error names the field and quotes the value, a validation
	// error names the variable.
	tests := []struct {
		name    string
		environ map[string]string
		wantIn  string
	}{
		{name: "no database", environ: without("DATABASE_URL"), wantIn: "DATABASE_URL"},
		{name: "no oidc issuer", environ: without("OIDC_ISSUER_URL"), wantIn: "OIDC_ISSUER_URL"},
		{name: "no oidc client secret", environ: without("OIDC_CLIENT_SECRET"), wantIn: "OIDC_CLIENT_SECRET"},
		{name: "no oidc redirect url", environ: without("OIDC_REDIRECT_URL"), wantIn: "OIDC_REDIRECT_URL"},
		{name: "several audiences", environ: with(map[string]string{"OIDC_ACCESS_TOKEN_AUDIENCE": "a,b"}), wantIn: "single audience"},
		{name: "issuers without an audience", environ: with(map[string]string{keyIssuers: "https://other.example.com/"}), wantIn: "OIDC_ACCESS_TOKEN_AUDIENCE"},
		{name: "idle longer than max", environ: with(map[string]string{"SESSION_MAX_LIFETIME": "1h", "SESSION_IDLE_TIMEOUT": "2h"}), wantIn: "SESSION_"},
		{name: "days are not a go duration", environ: with(map[string]string{"SESSION_MAX_LIFETIME": "7d"}), wantIn: `"7d"`},
		{name: "negative audit log retention", environ: with(map[string]string{"AUDIT_LOG_RETENTION": "-1h"}), wantIn: "AUDIT_LOG_RETENTION"},
		{name: "zero logout retention", environ: with(map[string]string{"OIDC_LOGOUT_RETENTION": "0s"}), wantIn: "OIDC_LOGOUT_RETENTION"},
		{name: "bad archive mode", environ: with(map[string]string{"ARCHIVE_FILE_MODE": "4755"}), wantIn: `"4755"`},
		{name: "bad subnet", environ: with(map[string]string{"TRUSTED_PROXIES": "not-a-cidr"}), wantIn: `"not-a-cidr"`},
		{name: "not a bool", environ: with(map[string]string{"ANONYMOUS_DISABLED": "yes"}), wantIn: `"yes"`},
		{name: "amqp url scheme", environ: with(map[string]string{keyAMQPURL: "http://rabbit"}), wantIn: keyAMQPURL},
		{name: "short discovery secret", environ: with(map[string]string{keyDiscoverySecret: "short", keyServiceURL: tilesURL}), wantIn: keyDiscoverySecret},
		{name: "discovery without url", environ: with(map[string]string{keyDiscoverySecret: testSecret}), wantIn: keyServiceURL},
		{name: "discovery with a bad url", environ: with(map[string]string{keyDiscoverySecret: testSecret, keyServiceURL: "tiles"}), wantIn: keyServiceURL},
		{name: "address server without token", environ: with(map[string]string{keyAddressURL: "https://address.example.com"}), wantIn: keyAddressToken},
		{name: "plain http address server", environ: with(map[string]string{keyAddressURL: "http://address", keyAddressToken: "t"}), wantIn: keyAddressURL},
		{name: "short address sync interval", environ: with(map[string]string{"ADDRESS_SYNC_INTERVAL": "30s"}), wantIn: "ADDRESS_SYNC_INTERVAL"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := load(tc.environ)
			if err == nil || !strings.Contains(err.Error(), tc.wantIn) {
				t.Fatalf("load error = %v, want one naming %q", err, tc.wantIn)
			}
		})
	}
}

func TestLoadAccepts(t *testing.T) {
	t.Parallel()

	const issuer = "https://idp.example.com/application/o/tiles/"

	tests := []struct {
		name    string
		environ map[string]string
		check   func(t *testing.T, c Config)
	}{
		{
			name:    "lists are trimmed",
			environ: with(map[string]string{"CORS_ALLOWED_ORIGINS": " https://a.example.com , ,https://b.example.com"}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				if len(c.CORSAllowedOrigins) != 2 || c.CORSAllowedOrigins[1] != "https://b.example.com" {
					t.Errorf("origins = %q", c.CORSAllowedOrigins)
				}
			},
		},
		{
			name: "access tokens of the login provider and another issuer",
			environ: with(map[string]string{
				"OIDC_ACCESS_TOKEN_AUDIENCE": "spa", keyIssuers: issuer + ",https://idp.example.com/application/o/spa/",
			}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				opts := c.OIDC.VerifierOptions()
				if opts.Audience != "spa" || opts.ClientID != clientID || opts.Issuer != issuer {
					t.Errorf("verifier options = %+v", opts)
				}

				// tmd-kit refuses the login provider given again as a
				// trusted issuer.
				if len(opts.TrustedIssuers) != 1 || opts.TrustedIssuers[0] != "https://idp.example.com/application/o/spa/" {
					t.Errorf("trusted issuers = %q", opts.TrustedIssuers)
				}
			},
		},
		{
			name:    "logout tokens only",
			environ: minimal(),
			check: func(t *testing.T, c Config) {
				t.Helper()

				if opts := c.OIDC.VerifierOptions(); opts.Audience != clientID {
					t.Errorf("audience = %q, want the client id", opts.Audience)
				}
			},
		},
		{
			name: "address server found by discovery",
			environ: with(map[string]string{
				keyAMQPURL: "amqp://rabbit:5672/", keyDiscoverySecret: testSecret, keyServiceURL: tilesURL,
			}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				if !c.AddressServer.Discover {
					t.Error("the address server should be discovered")
				}
			},
		},
		{
			name: "a configured address server is not discovered",
			environ: with(map[string]string{
				keyAMQPURL: "amqp://rabbit:5672/", keyDiscoverySecret: testSecret, keyServiceURL: tilesURL,
				keyAddressURL: "https://address.example.com", keyAddressToken: "t",
			}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				if c.AddressServer.Discover {
					t.Error("a configured address server must not be discovered")
				}
			},
		},
		{
			name:    "audit logs kept forever",
			environ: with(map[string]string{"AUDIT_LOG_RETENTION": "0"}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				if c.AuditLogRetention != 0 {
					t.Errorf("retention = %s, want 0", c.AuditLogRetention)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, err := load(tc.environ)
			if err != nil {
				t.Fatalf("load: %v", err)
			}

			tc.check(t, c)
		})
	}
}

func TestFileModeUnmarshalText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    fs.FileMode
		wantErr bool
	}{
		{name: "leading zero", raw: "0644", want: 0o644},
		{name: "no leading zero", raw: "644", want: 0o644},
		{name: "go octal prefix", raw: "0o640", want: 0o640},
		{name: "surrounding blanks", raw: " 0600 ", want: 0o600},
		{name: "every permission bit", raw: "0777", want: 0o777},
		{name: "empty", raw: "", wantErr: true},
		{name: "not octal", raw: "999", wantErr: true},
		{name: "not a number", raw: "abc", wantErr: true},
		{name: "sticky bit", raw: "01000", wantErr: true},
		{name: "setuid", raw: "4755", wantErr: true},
		{name: "negative", raw: "-644", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got FileMode

			err := got.UnmarshalText([]byte(tt.raw))
			if (err != nil) != tt.wantErr {
				t.Fatalf("UnmarshalText(%q) error = %v, want error %v", tt.raw, err, tt.wantErr)
			}

			if !tt.wantErr && fs.FileMode(got) != tt.want {
				t.Errorf("UnmarshalText(%q) = %#o; want %#o", tt.raw, got, tt.want)
			}
		})
	}
}

func TestSubnetsUnmarshalText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		want     []string
		contains string
		wantErr  bool
	}{
		{name: "empty", raw: ""},
		{name: "blank entries are skipped", raw: " , 10.0.0.0/8 , ", want: []string{"10.0.0.0/8"}, contains: "10.1.2.3"},
		{name: "several cidrs", raw: "10.0.0.0/8,192.168.1.0/24", want: []string{"10.0.0.0/8", "192.168.1.0/24"}},
		{name: "bare ips are single hosts", raw: "10.0.0.1,::1", want: []string{"10.0.0.1/32", "::1/128"}},
		{name: "invalid cidr", raw: "not-a-cidr", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got Subnets

			err := got.UnmarshalText([]byte(tt.raw))
			if (err != nil) != tt.wantErr {
				t.Fatalf("UnmarshalText(%q) error = %v, want error %v", tt.raw, err, tt.wantErr)
			}

			if len(got) != len(tt.want) {
				t.Fatalf("UnmarshalText(%q) = %v, want %v", tt.raw, got, tt.want)
			}

			for i, subnet := range got {
				if subnet.String() != tt.want[i] {
					t.Errorf("subnet %d = %s, want %s", i, subnet, tt.want[i])
				}
			}

			if tt.contains != "" && !got[0].Contains(net.ParseIP(tt.contains)) {
				t.Errorf("%s should contain %s", got[0], tt.contains)
			}
		})
	}
}
