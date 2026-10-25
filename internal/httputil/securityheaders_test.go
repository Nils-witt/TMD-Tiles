package httputil

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		tls       bool
		proto     string
		wantHSTS  bool
		handler   http.HandlerFunc
		wantCache string
	}{
		{name: "plain http gets no hsts", wantCache: defaultCacheControl},
		{name: "direct tls gets hsts", tls: true, wantHSTS: true, wantCache: defaultCacheControl},
		{name: "tls-terminating proxy gets hsts", proto: "https", wantHSTS: true, wantCache: defaultCacheControl},
		{name: "proxy forwarding plain http gets no hsts", proto: "http", wantCache: defaultCacheControl},
		{
			name: "handler replaces the caching default",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Cache-Control", "private, max-age=60")
			},
			wantCache: "private, max-age=60",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps", nil)
			if tt.tls {
				r.TLS = &tls.ConnectionState{}
			}

			if tt.proto != "" {
				r.Header.Set("X-Forwarded-Proto", tt.proto)
			}

			next := tt.handler
			if next == nil {
				next = func(http.ResponseWriter, *http.Request) {}
			}

			w := httptest.NewRecorder()
			SecurityHeaders(next).ServeHTTP(w, r)

			want := map[string]string{
				"Content-Security-Policy": apiContentSecurityPolicy,
				"X-Content-Type-Options":  "nosniff",
				"X-Frame-Options":         "DENY",
				"Referrer-Policy":         "no-referrer",
				"Cache-Control":           tt.wantCache,
			}
			for name, value := range want {
				if got := w.Header().Get(name); got != value {
					t.Errorf("%s = %q, want %q", name, got, value)
				}
			}

			if got := w.Header().Get("Strict-Transport-Security"); (got != "") != tt.wantHSTS {
				t.Errorf("Strict-Transport-Security = %q, want present %v", got, tt.wantHSTS)
			}
		})
	}
}
