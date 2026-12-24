package http

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"nilswitt.dev/tmd-kit/proxyauth"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

const usersPath = "/users"

// TestClientCertificate checks what the clients an mTLS proxy names reach on
// the real route table.
func TestClientCertificate(t *testing.T) {
	t.Parallel()

	const (
		cnHeader = "X-SSL-Client-CN"
		origin   = "https://spa.example.com"
	)

	env := newTokenEnv(t)

	certificates, err := proxyauth.New(proxyauth.Config{
		Header: cnHeader, TrustedProxies: proxyauth.Prefixes{netip.MustParsePrefix("10.0.0.1/32")},
	}, []string{origin})
	if err != nil {
		t.Fatal(err)
	}

	h := New(Deps{
		Store: env.st, Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(), Tokens: env.services,
		DataRoot: t.TempDir(), Certificates: certificates, CORSAllowedOrigins: []string{origin},
	})

	createMap := func(visibleToAll bool) string {
		t.Helper()

		m, err := env.st.CreateMap(t.Context(), domain.NewMap{Name: "cert-" + uuid.NewString()[:8], CreatedBy: env.user.username, CurrentVersion: "1", VisibleToAll: visibleToAll})
		if err != nil {
			t.Fatalf("CreateMap: %v", err)
		}

		return m.UUID.String()
	}

	public, private := createMap(true), createMap(false)
	owner, admin, unknown := env.user.username, env.admin.username, "nobody-"+uuid.NewString()

	do := func(method, path, cn string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader("{}"))
		r.RemoteAddr = "10.0.0.1:1234"
		r.Header.Set(cnHeader, cn)
		r.Header.Set("Origin", origin)

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w
	}

	tile := func(id string) string { return mapsPath + "/" + id + "/version/1/0/0/0.png" }

	for _, tt := range []struct {
		name, method, path, cn string
		want                   int
	}{
		{"owner sees their private map", http.MethodGet, mapsPath + "/" + private, owner, http.StatusOK},
		{"unknown name", http.MethodGet, mapsPath + "/" + public, unknown, http.StatusUnauthorized},
		{"unknown name reads no tiles", http.MethodGet, tile(public), unknown, http.StatusUnauthorized},
		{"owner reads private tiles", http.MethodGet, tile(private), owner, http.StatusNotFound}, // no such file
		{"admin uses admin routes", http.MethodGet, usersPath, admin, http.StatusOK},
		{"others don't", http.MethodGet, usersPath, owner, http.StatusForbidden},
		{"tokens stay closed", http.MethodGet, apiTokensPath, owner, http.StatusForbidden},
		{"no certificate", http.MethodGet, mapsPath, "", http.StatusUnauthorized},
	} {
		if w := do(tt.method, tt.path, tt.cn); w.Code != tt.want {
			t.Errorf("%s: %s %s = %d (%s), want %d", tt.name, tt.method, tt.path, w.Code, w.Body.String(), tt.want)
		}
	}

	w := do(http.MethodGet, mapsPath, owner)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), public) || !strings.Contains(w.Body.String(), private) {
		t.Errorf("GET /maps as the owner = %d, want both maps", w.Code)
	}

	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Access-Control-Allow-Credentials = %q, want true", got)
	}

	if w := do(http.MethodDelete, mapsPath+"/"+private, owner); w.Code >= http.StatusBadRequest {
		t.Errorf("the owner deletes their map: %d (%s)", w.Code, w.Body.String())
	}
}

// TestClientCertificateWebSocket checks that only /ws takes a certificate on a
// WebSocket handshake, and only from the server's own site.
func TestClientCertificateWebSocket(t *testing.T) {
	t.Parallel()

	const (
		cnHeader = "X-SSL-Client-CN"
		wsPath   = "/ws"
	)

	env := newTokenEnv(t)

	certificates, err := proxyauth.New(proxyauth.Config{
		Header: cnHeader, TrustedProxies: proxyauth.Prefixes{netip.MustParsePrefix("127.0.0.1/32")},
	}, []string{"*"})
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(New(Deps{
		Store: env.st, Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(), Tokens: env.services,
		Certificates: certificates, CORSAllowedOrigins: []string{"*"},
	}))
	t.Cleanup(srv.Close)

	for _, tt := range []struct {
		name, path, cn, origin string
		want                   int
	}{
		{"own site", wsPath, env.user.username, srv.URL, http.StatusSwitchingProtocols},
		{"another site", wsPath, env.user.username, "https://evil.example", http.StatusForbidden},
		{"unknown name", wsPath, "nobody-" + uuid.NewString(), srv.URL, http.StatusUnauthorized},
		{"no certificate", wsPath, "", srv.URL, http.StatusUnauthorized},
		{"a rejected token doesn't fall back", wsPath + "?token=garbage", env.user.username, srv.URL, http.StatusUnauthorized},
		{"another route", mapsPath, env.user.username, srv.URL, http.StatusUnauthorized},
	} {
		c, resp, err := websocket.Dial(t.Context(), srv.URL+tt.path, &websocket.DialOptions{
			HTTPHeader: http.Header{cnHeader: {tt.cn}, "Origin": {tt.origin}},
		})
		if err == nil {
			_ = c.CloseNow()
		}

		if resp == nil {
			t.Errorf("%s: no response: %v", tt.name, err)
			continue
		}

		// A completed handshake leaves no body to close.
		if resp.Body != nil {
			_ = resp.Body.Close()
		}

		if resp.StatusCode != tt.want {
			t.Errorf("%s: handshake = %d, want %d", tt.name, resp.StatusCode, tt.want)
		}
	}
}
