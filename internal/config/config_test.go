package config

import (
	"io/fs"
	"maps"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"nilswitt.dev/tmd-kit/proxyauth"
)

// testSecret is just long enough for service discovery.
var testSecret = strings.Repeat("s", 32)

const (
	keyDiscoverySecret = "SERVICE_DISCOVERY_SECRET"
	keyServiceURL      = "SERVICE_URL"
	keyAddressURL      = "ADDRESS_URL"
	keyAddressToken    = "ADDRESS_TOKEN"
	keyAMQPURL         = "AMQP_URL"
	keyMaxUpload       = "MAX_UPLOAD_BYTES"
	keyLogoutRetention = "OIDC_LOGOUT_RETENTION"
	tilesURL           = "http://tiles:8080"
	keyIssuers         = "OIDC_TRUSTED_ISSUERS"
	keyReadOnly        = "OIDC_READONLY_ISSUERS"
	tilesIssuer        = "https://idp.example.com/application/o/tiles/"
	spaIssuer          = "https://idp.example.com/application/o/spa/"
	clientID           = "tiles"
)

// minimal is the smallest environment the server starts with.
func minimal() map[string]string {
	return map[string]string{
		"DATABASE_URL":   "postgres://db:5432/tiles",
		"OIDC_ISSUER":    tilesIssuer,
		"OIDC_CLIENT_ID": clientID,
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

	if c.HTTPAddr != ":8080" || c.DataRoot != "./data/overlays" || c.KeysDir != "./data/keys" {
		t.Errorf("http addr, data root, keys dir = %q, %q, %q", c.HTTPAddr, c.DataRoot, c.KeysDir)
	}

	if opts := c.OIDC.Options(); opts.Audience != clientID || opts.GroupsClaim != "groups" {
		t.Errorf("verifier options = %+v, want the client id as audience and the groups claim", opts)
	}

	if strings.Join(c.OIDC.Scopes, " ") != "openid profile email offline_access" {
		t.Errorf("scopes = %q", c.OIDC.Scopes)
	}

	if c.Archives.FileMode != 0o600 || c.Archives.DirMode != 0o750 {
		t.Errorf("archive modes = %#o, %#o, want 0600, 0750", c.Archives.FileMode, c.Archives.DirMode)
	}

	if c.MaxUploadBytes != 5<<30 {
		t.Errorf("max upload bytes = %d, want 5 GiB", c.MaxUploadBytes)
	}

	if c.AuditLogRetention != 365*24*time.Hour || c.Logout.Retention != 48*time.Hour || c.Address.SyncInterval != 15*time.Minute {
		t.Errorf("retentions and intervals = %s, %s, %s", c.AuditLogRetention, c.Logout.Retention, c.Address.SyncInterval)
	}

	if c.Logout.Exchange != "oidc.logout" || c.Logout.Queue != "oidc.logout.tiles" || c.Discovery.AnnounceInterval != time.Minute {
		t.Errorf("logout exchange, queue, announce interval = %q, %q, %s", c.Logout.Exchange, c.Logout.Queue, c.Discovery.AnnounceInterval)
	}

	if c.ProxyAuth.Match != proxyauth.MatchUsername {
		t.Errorf("proxy auth match = %q", c.ProxyAuth.Match)
	}

	if c.Address.Discover {
		t.Error("address discovery must be off by default")
	}

	if c.Renamed != nil {
		t.Errorf("renamed = %q, want none", c.Renamed)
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
		{name: "bare port as http addr", environ: with(map[string]string{"HTTP_ADDR": "8080"}), wantIn: "HTTP_ADDR"},
		{name: "no oidc issuer", environ: without("OIDC_ISSUER"), wantIn: "OIDC_ISSUER"},
		{name: "no oidc client id", environ: without("OIDC_CLIENT_ID"), wantIn: "OIDC_CLIENT_ID"},
		{name: "several audiences", environ: with(map[string]string{"OIDC_AUDIENCE": "a,b"}), wantIn: "single audience"},
		{name: "issuer both trusted and read-only", environ: with(map[string]string{keyIssuers: spaIssuer, keyReadOnly: spaIssuer}), wantIn: "OIDC_READONLY_ISSUERS"},
		{name: "login issuer read-only", environ: with(map[string]string{keyReadOnly: tilesIssuer}), wantIn: "OIDC_READONLY_ISSUERS"},
		{name: "no scopes", environ: with(map[string]string{"OIDC_SCOPES": " "}), wantIn: "OIDC_SCOPES"},
		{name: "logouts forgotten before the tokens expire", environ: with(map[string]string{keyLogoutRetention: "24h"}), wantIn: "at least 24h5m"},
		{name: "days are not a go duration", environ: with(map[string]string{keyLogoutRetention: "7d"}), wantIn: `"7d"`},
		{name: "negative audit log retention", environ: with(map[string]string{"AUDIT_LOG_RETENTION": "-1h"}), wantIn: "AUDIT_LOG_RETENTION"},
		{name: "zero upload limit", environ: with(map[string]string{keyMaxUpload: "0"}), wantIn: keyMaxUpload},
		{name: "upload limit over the extraction limit", environ: with(map[string]string{keyMaxUpload: "17179869185"}), wantIn: keyMaxUpload},
		{name: "upload limit with a unit", environ: with(map[string]string{keyMaxUpload: "5GB"}), wantIn: `"5GB"`},
		{name: "zero logout retention", environ: with(map[string]string{keyLogoutRetention: "0s"}), wantIn: "OIDC_LOGOUT_RETENTION"},
		{name: "bad archive mode", environ: with(map[string]string{"ARCHIVE_FILE_MODE": "4755"}), wantIn: `"4755"`},
		{name: "bad subnet", environ: with(map[string]string{"TRUSTED_PROXIES": "not-a-cidr"}), wantIn: `"not-a-cidr"`},
		{name: "proxy header without proxies", environ: with(map[string]string{"PROXY_AUTH_HEADER": "X-SSL-Client-CN"}), wantIn: "TRUSTED_PROXIES"},
		{name: "unknown certificate match", environ: with(map[string]string{"PROXY_AUTH_MATCH": "mail"}), wantIn: "PROXY_AUTH_MATCH"},
		{name: "not a bool", environ: with(map[string]string{"ANONYMOUS_DISABLED": "yes"}), wantIn: `"yes"`},
		{name: "screen keys without a scheme", environ: with(map[string]string{"SCREEN_KEYS_URL": "api:8080"}), wantIn: "SCREEN_KEYS_URL"},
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
			name:    "proxy header with proxies",
			environ: with(map[string]string{"PROXY_AUTH_HEADER": " X-SSL-Client-CN ", "PROXY_AUTH_MATCH": " Email ", "TRUSTED_PROXIES": "10.0.0.1"}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				if c.ProxyAuth.Header != "X-SSL-Client-CN" {
					t.Errorf("proxy auth header = %q", c.ProxyAuth.Header)
				}

				if c.ProxyAuth.Match != proxyauth.MatchEmail {
					t.Errorf("proxy auth match = %q", c.ProxyAuth.Match)
				}
			},
		},
		{
			name:    "trusted and read-only issuers",
			environ: with(map[string]string{"OIDC_AUDIENCE": "tiles-api", keyIssuers: tilesIssuer + "," + spaIssuer + "x", keyReadOnly: " " + spaIssuer + " "}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				opts := c.OIDC.Options()
				if opts.Audience != "tiles-api" || opts.ClientID != clientID || opts.Issuer != tilesIssuer {
					t.Errorf("verifier options = %+v", opts)
				}

				// tmd-kit refuses the provider given again as a trusted
				// issuer.
				if len(opts.TrustedIssuers) != 1 || opts.TrustedIssuers[0] != spaIssuer+"x" {
					t.Errorf("trusted issuers = %q", opts.TrustedIssuers)
				}

				if got := c.OIDC.Issuers(); len(got) != 3 || got[2] != spaIssuer {
					t.Errorf("issuers = %q", got)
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

				if !c.Address.Discover {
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

				if c.Address.Discover {
					t.Error("a configured address server must not be discovered")
				}
			},
		},
		{
			name:    "http addr with a host",
			environ: with(map[string]string{"HTTP_ADDR": " 127.0.0.1:8085 "}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				if c.HTTPAddr != "127.0.0.1:8085" {
					t.Errorf("http addr = %q", c.HTTPAddr)
				}
			},
		},
		{
			name: "plain http address server allowed",
			environ: with(map[string]string{
				keyAddressURL: "http://address:8080", keyAddressToken: "t", "ADDRESS_ALLOW_HTTP": "true",
			}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				if c.Address.URL != "http://address:8080" || c.Address.Token != "t" || !c.Address.AllowHTTP {
					t.Errorf("address = %+v", c.Address)
				}
			},
		},
		{
			name:    "renamed variables are reported, not read",
			environ: with(map[string]string{"PORT": "80", "ADDRESS_SERVER_URL": "https://address.example.com"}),
			check: func(t *testing.T, c Config) {
				t.Helper()

				want := []string{"ADDRESS_SERVER_URL (now ADDRESS_URL)", "PORT (now HTTP_ADDR)"}
				if !slices.Equal(c.Renamed, want) {
					t.Errorf("renamed = %q, want %q", c.Renamed, want)
				}

				if c.HTTPAddr != ":8080" || c.Address.URL != "" {
					t.Errorf("http addr, address url = %q, %q, want the defaults", c.HTTPAddr, c.Address.URL)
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

func TestLoadCache(t *testing.T) {
	t.Parallel()

	environ := with(map[string]string{
		"INSTANCE_ROLE": "cache", "INSTANCE_KEYS_DIR": "/keys", "INSTANCE_API_URL": "http://api:8080", "KEYS_DIR": "/data/keys",
		"CLOUD_URL": "https://tiles.example.com", "CLOUD_SERVER_ID": "0190a3f0-0000-7000-8000-000000000000", "CLOUD_PUBLIC_KEY_FILE": "/cloud.pem",
	})

	// It must start without the provider.
	if c, err := load(environ); err != nil || !c.Instance.ReadOnly() || c.OIDC.CacheDir != "/data/keys/oidc" {
		t.Errorf("load: %+v, cache dir %q, %v", c.Instance, c.OIDC.CacheDir, err)
	}

	environ["REPLICA_FILES_MIN_RATE"] = "-1"

	if _, err := load(environ); err == nil {
		t.Error("load took a negative REPLICA_FILES_MIN_RATE")
	}
}
