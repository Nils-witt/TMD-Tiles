package httputil

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	headerForwardedFor = "X-Forwarded-For"
	headerRealIP       = "X-Real-IP"

	testClientIP    = "203.0.113.5"
	testSpoofedIP   = "10.9.9.9"
	testRealIP      = "198.51.100.7"
	testProxyIP     = "10.0.0.1"
	testInnerProxy  = "10.0.0.2"
	testProxyAddr   = testProxyIP + ":1234"
	testUntrusted   = "192.0.2.44"
	testUntrustAddr = testUntrusted + ":1234"
)

func mustCIDR(t *testing.T, s string) *net.IPNet {
	t.Helper()

	_, n, err := net.ParseCIDR(s)
	if err != nil {
		t.Fatalf("ParseCIDR(%q): %v", s, err)
	}

	return n
}

func TestClientIP(t *testing.T) {
	t.Parallel()

	trusted := []*net.IPNet{mustCIDR(t, "10.0.0.0/24")}

	tests := []struct {
		name       string
		headers    map[string][]string
		remoteAddr string
		trusted    []*net.IPNet
		want       string
	}{
		{
			name:       "no trusted proxies ignores x-forwarded-for",
			headers:    map[string][]string{headerForwardedFor: {testClientIP}},
			remoteAddr: testProxyAddr,
			want:       testProxyIP,
		},
		{
			name:       "untrusted peer ignores x-forwarded-for",
			headers:    map[string][]string{headerForwardedFor: {testSpoofedIP}},
			remoteAddr: testUntrustAddr,
			trusted:    trusted,
			want:       testUntrusted,
		},
		{
			name:       "untrusted peer ignores x-real-ip",
			headers:    map[string][]string{headerRealIP: {testRealIP}},
			remoteAddr: testUntrustAddr,
			trusted:    trusted,
			want:       testUntrusted,
		},
		{
			name:       "trusted proxy single entry",
			headers:    map[string][]string{headerForwardedFor: {testClientIP}},
			remoteAddr: testProxyAddr,
			trusted:    trusted,
			want:       testClientIP,
		},
		{
			name:       "client-supplied entries left of the client are ignored",
			headers:    map[string][]string{headerForwardedFor: {testSpoofedIP + ", " + testClientIP}},
			remoteAddr: testProxyAddr,
			trusted:    trusted,
			want:       testClientIP,
		},
		{
			name:       "trusted proxy chain is skipped",
			headers:    map[string][]string{headerForwardedFor: {testSpoofedIP + ", " + testClientIP + ", " + testInnerProxy}},
			remoteAddr: testProxyAddr,
			trusted:    trusted,
			want:       testClientIP,
		},
		{
			name:       "multiple header lines are combined",
			headers:    map[string][]string{headerForwardedFor: {testSpoofedIP, testClientIP}},
			remoteAddr: testProxyAddr,
			trusted:    trusted,
			want:       testClientIP,
		},
		{
			name:       "all hops trusted uses left-most",
			headers:    map[string][]string{headerForwardedFor: {testInnerProxy + ", " + testProxyIP}},
			remoteAddr: testProxyAddr,
			trusted:    trusted,
			want:       testInnerProxy,
		},
		{
			name:       "x-real-ip used from trusted proxy without x-forwarded-for",
			headers:    map[string][]string{headerRealIP: {testRealIP}},
			remoteAddr: testProxyAddr,
			trusted:    trusted,
			want:       testRealIP,
		},
		{
			name:       "x-forwarded-for preferred over x-real-ip",
			headers:    map[string][]string{headerForwardedFor: {testClientIP}, headerRealIP: {testRealIP}},
			remoteAddr: testProxyAddr,
			trusted:    trusted,
			want:       testClientIP,
		},
		{
			name:       "trusted proxy without headers falls back to remote addr",
			remoteAddr: testProxyAddr,
			trusted:    trusted,
			want:       testProxyIP,
		},
		{
			name:       "remote addr without port",
			remoteAddr: testUntrusted,
			want:       testUntrusted,
		},
		{
			name:       "ipv6 remote addr",
			remoteAddr: "[::1]:1234",
			want:       "::1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remoteAddr

			for k, values := range tt.headers {
				for _, v := range values {
					r.Header.Add(k, v)
				}
			}

			got := ClientIP(r, tt.trusted)

			want := net.ParseIP(tt.want)
			if !got.Equal(want) {
				t.Errorf("ClientIP() = %v, want %v", got, want)
			}
		})
	}
}

func TestClientIPUnparseable(t *testing.T) {
	t.Parallel()

	trusted := []*net.IPNet{mustCIDR(t, "10.0.0.0/24")}

	nilCases := []struct {
		name       string
		forwarded  string
		remoteAddr string
	}{
		{name: "unparseable remote addr", remoteAddr: "not-an-address:not-a-port:extra"},
		{name: "unparseable x-forwarded-for entry from trusted proxy", forwarded: "not-an-ip", remoteAddr: testProxyAddr},
	}

	for _, tt := range nilCases {
		t.Run(tt.name+" returns nil", func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remoteAddr

			if tt.forwarded != "" {
				r.Header.Set(headerForwardedFor, tt.forwarded)
			}

			if got := ClientIP(r, trusted); got != nil {
				t.Errorf("ClientIP() = %v, want nil", got)
			}
		})
	}
}

func TestIPInSubnets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ip      net.IP
		subnets []*net.IPNet
		want    bool
	}{
		{
			name:    "empty subnets is unrestricted",
			ip:      net.ParseIP("203.0.113.5"),
			subnets: nil,
			want:    true,
		},
		{
			name:    "nil IP never matches non-empty subnets",
			ip:      nil,
			subnets: []*net.IPNet{mustCIDR(t, "10.0.0.0/8")},
			want:    false,
		},
		{
			name:    "IPv4 match",
			ip:      net.ParseIP("10.1.2.3"),
			subnets: []*net.IPNet{mustCIDR(t, "10.0.0.0/8")},
			want:    true,
		},
		{
			name:    "IPv4 no match",
			ip:      net.ParseIP("192.168.1.1"),
			subnets: []*net.IPNet{mustCIDR(t, "10.0.0.0/8")},
			want:    false,
		},
		{
			name:    "matches second of multiple subnets",
			ip:      net.ParseIP("192.168.1.1"),
			subnets: []*net.IPNet{mustCIDR(t, "10.0.0.0/8"), mustCIDR(t, "192.168.0.0/16")},
			want:    true,
		},
		{
			name:    "IPv6 match",
			ip:      net.ParseIP("::1"),
			subnets: []*net.IPNet{mustCIDR(t, "::1/128")},
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := IPInSubnets(tt.ip, tt.subnets); got != tt.want {
				t.Errorf("IPInSubnets() = %v, want %v", got, tt.want)
			}
		})
	}
}
