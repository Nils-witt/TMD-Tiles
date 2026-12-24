package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

const (
	dnHeader    = "X-SSL-Client-DN"
	proxyPeer   = "10.0.0.1:1234"
	aliceDN     = "CN=alice,O=Example,C=DE"
	failingName = "failing"
)

var errAccountsDown = errors.New("database down")

// fakeCertificateAccounts knows only alice.
type fakeCertificateAccounts struct{}

func (fakeCertificateAccounts) FindUserByCommonName(_ context.Context, commonName string) (string, error) {
	switch commonName {
	case testUsername:
		return testUsername, nil
	case failingName:
		return "", errAccountsDown
	default:
		return "", domain.ErrUserNotFound
	}
}

func TestProxyAuth(t *testing.T) {
	t.Parallel()

	f := newAPIKeyFixture(t)

	_, trusted, err := net.ParseCIDR("10.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}

	certificate := func(username string) probe {
		return probe{called: true, username: username, readOnly: true, delegated: true, method: MethodCertificate}
	}

	tests := []struct {
		name       string
		off        bool
		method     string
		peer       string
		dn         string
		headers    map[string]string
		query      string
		wantStatus int
		want       probe
	}{
		{name: "account of the common name", dn: aliceDN, wantStatus: http.StatusOK, want: certificate(testUsername)},
		{name: "head", method: http.MethodHead, dn: aliceDN, wantStatus: http.StatusOK, want: certificate(testUsername)},
		{name: "no account is a guest", dn: "CN=bob,O=Example", wantStatus: http.StatusOK, want: certificate("certificate:CN=bob,O=Example")},
		{name: "a name inside another attribute doesn't count", dn: `O=x\,CN\=alice`, wantStatus: http.StatusOK, want: certificate(`certificate:O=x\,CN\=alice`)},
		{name: "not a dn is a guest", dn: "alice", wantStatus: http.StatusOK, want: certificate("certificate:alice")},
		{name: "may not write", method: http.MethodPost, dn: aliceDN, wantStatus: http.StatusForbidden},
		{name: "account lookup fails", dn: "CN=" + failingName, wantStatus: http.StatusInternalServerError},
		{name: "no certificate", wantStatus: http.StatusUnauthorized},
		{name: "untrusted peer", peer: "192.0.2.1:1234", dn: aliceDN, wantStatus: http.StatusUnauthorized},
		{
			name: "untrusted peer naming the proxy as the client", peer: "192.0.2.1:1234", dn: aliceDN,
			headers: map[string]string{"X-Forwarded-For": "10.0.0.1"}, wantStatus: http.StatusUnauthorized,
		},
		{name: "turned off", off: true, dn: aliceDN, wantStatus: http.StatusUnauthorized},
		{
			name: "websocket handshake", dn: aliceDN,
			headers: map[string]string{"Connection": "Upgrade", "Upgrade": "websocket"}, wantStatus: http.StatusUnauthorized,
		},
		{
			name: "a bearer token wins", method: http.MethodPost, dn: aliceDN,
			headers: map[string]string{"Authorization": "Bearer " + testAPIToken}, wantStatus: http.StatusOK,
			want: probe{called: true, username: testAPITokenOwner, apiTokenID: testAPITokenID, delegated: true, method: "api_token"},
		},
		{name: "an invalid ?token= doesn't fall back", dn: aliceDN, query: "token=garbage", wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			method, peer := tt.method, tt.peer
			if method == "" {
				method = http.MethodGet
			}

			if peer == "" {
				peer = proxyPeer
			}

			r := httptest.NewRequestWithContext(t.Context(), method, "/maps?"+tt.query, nil)
			r.RemoteAddr = peer

			if tt.dn != "" {
				r.Header.Set(dnHeader, tt.dn)
			}

			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}

			proxy := ProxyAuth{Header: dnHeader, TrustedProxies: []*net.IPNet{trusted}, Accounts: fakeCertificateAccounts{}}
			if tt.off {
				proxy.Header = ""
			}

			var p probe

			w := httptest.NewRecorder()
			next := p.handler()
			proxy.Middleware(next, Middleware(f.verifier, fakeAPITokens{}, fakeAccessTokens{}, next, true)).ServeHTTP(w, r)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}

			if p != tt.want {
				t.Fatalf("reached the handler as %+v, want %+v", p, tt.want)
			}
		})
	}
}
