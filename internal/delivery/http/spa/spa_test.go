package spa

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func testDist() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("<html></html>")},
		"favicon.svg":          {Data: []byte("<svg></svg>")},
		"assets/index-abc.js":  {Data: []byte("console.log(1)")},
		"assets/nested/x.json": {Data: []byte("{}")},
	}
}

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()

	h, err := handlerFS(testDist(), nil)
	if err != nil {
		t.Fatalf("handlerFS: %v", err)
	}

	return h
}

func TestFileExists(t *testing.T) {
	t.Parallel()

	sub := testDist()

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "root", path: "", want: false},
		{name: "file", path: "index.html", want: true},
		{name: "fingerprinted file", path: "assets/index-abc.js", want: true},
		{name: "directory", path: "assets", want: false},
		{name: "client-side route", path: "ui/maps/123", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := fileExists(fs.FS(sub), tt.path); got != tt.want {
				t.Errorf("fileExists(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestCacheControlFor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "fingerprinted script", path: "assets/index-aOTA0qtd.js", want: fingerprintedCacheControl},
		{name: "fingerprinted style sheet", path: "assets/index-DZ0Gglua.css", want: fingerprintedCacheControl},
		{name: "unfingerprinted file", path: "favicon.svg", want: revalidateCacheControl},
		{name: "index page", path: "index.html", want: revalidateCacheControl},
		{name: "name merely starting like the directory", path: "assetsfoo.js", want: revalidateCacheControl},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := cacheControlFor(tt.path); got != tt.want {
				t.Errorf("cacheControlFor(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestHandlerFSHeaders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		path      string
		wantCache string
	}{
		{name: "index page", path: "/", wantCache: revalidateCacheControl},
		{name: "client-side route", path: "/ui/maps", wantCache: revalidateCacheControl},
		{name: "unfingerprinted file", path: "/favicon.svg", wantCache: revalidateCacheControl},
		{name: "fingerprinted file", path: "/assets/index-abc.js", wantCache: fingerprintedCacheControl},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := httptest.NewRecorder()
			newTestHandler(t).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}

			if got := w.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy(nil) {
				t.Errorf("Content-Security-Policy = %q, want the SPA policy", got)
			}

			if got := w.Header().Get("Cache-Control"); got != tt.wantCache {
				t.Errorf("Cache-Control = %q, want %q", got, tt.wantCache)
			}
		})
	}
}

func TestOrigins(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		urls []string
		want []string
	}{
		{name: "none", urls: nil, want: nil},
		{
			name: "issuer and endpoints on one host",
			urls: []string{"https://id.example/application/o/tiles/", "https://id.example/application/o/token/"},
			want: []string{"https://id.example"},
		},
		{
			name: "token endpoint on another host and port",
			urls: []string{"https://id.example/realms/tmd", "https://token.example:8443/token"},
			want: []string{"https://id.example", "https://token.example:8443"},
		},
		{name: "empty and relative URLs", urls: []string{"", "/token", "id.example"}, want: nil},
		{name: "host that would split the policy", urls: []string{"https://a.example;script-src"}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Origins(tt.urls...); !slices.Equal(got, tt.want) {
				t.Errorf("Origins(%q) = %q, want %q", tt.urls, got, tt.want)
			}
		})
	}
}

func TestContentSecurityPolicyConnectSrc(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		origins []string
		want    string
	}{
		{name: "own origin only", origins: nil, want: "connect-src 'self';"},
		{
			name:    "with the provider",
			origins: []string{"https://id.example", "https://token.example"},
			want:    "connect-src 'self' https://id.example https://token.example;",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := contentSecurityPolicy(tt.origins); !strings.Contains(got, tt.want) {
				t.Errorf("policy %q lacks %q", got, tt.want)
			}
		})
	}
}
