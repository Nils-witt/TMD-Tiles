package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	kitauth "nilswitt.dev/tmd-kit/auth"
	"nilswitt.dev/tmd-kit/proxyauth"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

const (
	cnHeader    = "X-SSL-Client-CN"
	proxyPeer   = "10.0.0.1:1234"
	failingName = "failing"
	aliceEmail  = "alice@example.com"
	unknownName = "nobody"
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

func (fakeCertificateAccounts) FindUserByEmail(_ context.Context, email string) (string, error) {
	if email == aliceEmail {
		return testUsername, nil
	}

	return "", domain.ErrUserNotFound
}

func TestProxyAuth(t *testing.T) {
	t.Parallel()

	f := newAPIKeyFixture(t)

	certificates, err := proxyauth.New(proxyauth.Config{
		Header: cnHeader, TrustedProxies: proxyauth.Prefixes{netip.MustParsePrefix("10.0.0.1/32")},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	certificate := func(username string) probe {
		return probe{called: true, username: username, method: kitauth.MethodCertificate}
	}

	handshake := map[string]string{"Connection": "Upgrade", "Upgrade": "websocket"}

	tests := []struct {
		name       string
		off        bool
		email      bool
		webSocket  bool
		method     string
		peer       string
		cn         string
		headers    map[string]string
		query      string
		wantStatus int
		want       probe
	}{
		{name: "account of the common name", cn: testUsername, wantStatus: http.StatusOK, want: certificate(testUsername)},
		{name: "account of the email", email: true, cn: aliceEmail, wantStatus: http.StatusOK, want: certificate(testUsername)},
		{name: "a username is no email", email: true, cn: testUsername, wantStatus: http.StatusUnauthorized},
		{name: "an email is no username", cn: aliceEmail, wantStatus: http.StatusUnauthorized},
		{name: "head", method: http.MethodHead, cn: testUsername, wantStatus: http.StatusOK, want: certificate(testUsername)},
		{name: "no account", cn: unknownName, wantStatus: http.StatusUnauthorized},
		{name: "a dn isn't parsed", cn: "CN=alice,O=Example", wantStatus: http.StatusUnauthorized},
		{name: "blank name", cn: "  ", wantStatus: http.StatusUnauthorized},
		{name: "writes", method: http.MethodPost, cn: testUsername, wantStatus: http.StatusOK, want: certificate(testUsername)},
		{
			name: "another site doesn't write", method: http.MethodPost, cn: testUsername,
			headers: map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, wantStatus: http.StatusUnauthorized,
		},
		{name: "account lookup fails", cn: failingName, wantStatus: http.StatusInternalServerError},
		{name: "no certificate", wantStatus: http.StatusUnauthorized},
		{name: "untrusted peer", peer: "192.0.2.1:1234", cn: testUsername, wantStatus: http.StatusUnauthorized},
		{
			name: "untrusted peer naming the proxy as the client", peer: "192.0.2.1:1234", cn: testUsername,
			headers: map[string]string{"X-Forwarded-For": "10.0.0.1"}, wantStatus: http.StatusUnauthorized,
		},
		{name: "turned off", off: true, cn: testUsername, wantStatus: http.StatusUnauthorized},
		{
			name: "websocket handshake", cn: testUsername,
			headers: handshake, wantStatus: http.StatusUnauthorized,
		},
		{
			name: "websocket handshake on its route", webSocket: true, cn: testUsername,
			headers:    handshake,
			wantStatus: http.StatusOK, want: certificate(testUsername),
		},
		{
			name: "websocket handshake without an account", webSocket: true, cn: unknownName,
			headers: handshake, wantStatus: http.StatusUnauthorized,
		},
		{
			name: "an invalid ?token= doesn't fall back on a websocket", webSocket: true, cn: testUsername, query: "token=garbage",
			headers: handshake, wantStatus: http.StatusUnauthorized,
		},
		{
			name: "a bearer token wins", method: http.MethodPost, cn: testUsername,
			headers: map[string]string{"Authorization": "Bearer " + testAPIToken}, wantStatus: http.StatusOK,
			want: probe{called: true, username: testAPITokenOwner, apiTokenID: testAPITokenID, delegated: true, method: "api_token"},
		},
		{name: "an invalid ?token= doesn't fall back", cn: testUsername, query: "token=garbage", wantStatus: http.StatusUnauthorized},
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

			if tt.cn != "" {
				r.Header.Set(cnHeader, tt.cn)
			}

			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}

			proxy := ProxyAuth{Certificates: certificates, MatchEmail: tt.email, Accounts: fakeCertificateAccounts{}, WebSocket: tt.webSocket}
			if tt.off {
				proxy.Certificates = proxyauth.Authenticator{}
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
