package http

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

// TestClientCertificate checks what the clients an mTLS proxy names reach on
// the real route table.
func TestClientCertificate(t *testing.T) {
	t.Parallel()

	const (
		dnHeader = "X-SSL-Client-DN"
		origin   = "https://spa.example.com"
	)

	env := newTokenEnv(t)

	_, trusted, err := net.ParseCIDR("10.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}

	h := New(Deps{
		Store: env.st, Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(), Tokens: env.services,
		DataRoot: t.TempDir(), TrustedProxies: []*net.IPNet{trusted}, ProxyAuthHeader: dnHeader, CORSAllowedOrigins: []string{origin},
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
	owner, admin, guest := "CN="+env.user.username+",O=Example", "CN="+env.admin.username, "CN=guest-"+uuid.NewString()

	do := func(method, path, dn string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader("{}"))
		r.RemoteAddr = "10.0.0.1:1234"
		r.Header.Set(dnHeader, dn)
		r.Header.Set("Origin", origin)

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w
	}

	tile := func(id string) string { return mapsPath + "/" + id + "/version/1/0/0/0.png" }

	for _, tt := range []struct {
		name, method, path, dn string
		want                   int
	}{
		{"owner sees their private map", http.MethodGet, mapsPath + "/" + private, owner, http.StatusOK},
		{"guest sees a map visible to all", http.MethodGet, mapsPath + "/" + public, guest, http.StatusOK},
		{"guest doesn't see a private map", http.MethodGet, mapsPath + "/" + private, guest, http.StatusForbidden},
		{"guest reads the tiles of a map visible to all", http.MethodGet, tile(public), guest, http.StatusNotFound}, // no such file
		{"guest doesn't read private tiles", http.MethodGet, tile(private), guest, http.StatusForbidden},
		{"owner doesn't write", http.MethodDelete, mapsPath + "/" + private, owner, http.StatusForbidden},
		{"admin routes stay closed", http.MethodGet, "/users", admin, http.StatusForbidden},
		{"tokens stay closed", http.MethodGet, apiTokensPath, owner, http.StatusForbidden},
		{"no certificate", http.MethodGet, mapsPath, "", http.StatusUnauthorized},
	} {
		if w := do(tt.method, tt.path, tt.dn); w.Code != tt.want {
			t.Errorf("%s: %s %s = %d (%s), want %d", tt.name, tt.method, tt.path, w.Code, w.Body.String(), tt.want)
		}
	}

	for _, tt := range []struct {
		dn          string
		wantPrivate bool
	}{{owner, true}, {guest, false}} {
		w := do(http.MethodGet, mapsPath, tt.dn)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), public) || strings.Contains(w.Body.String(), private) != tt.wantPrivate {
			t.Errorf("GET /maps as %s = %d, want the public map, and the private one: %v", tt.dn, w.Code, tt.wantPrivate)
		}

		if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
			t.Errorf("Access-Control-Allow-Credentials = %q, want true", got)
		}
	}
}
