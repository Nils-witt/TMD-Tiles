package httputil

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCORS(t *testing.T) {
	t.Parallel()

	const (
		allowed = "https://app.example.com"
		other   = "https://evil.example.com"
		apiPath = "/maps"
	)

	excluded := []string{"/login", "/refresh", "/ui"}

	tests := []struct {
		name          string
		origins       []string
		method        string
		path          string
		origin        string
		requestMethod string
		wantNext      bool
		wantStatus    int
		wantAllow     string
		wantMethods   bool
		wantVary      bool
	}{
		{name: "empty list disables CORS", method: http.MethodGet, path: apiPath, origin: allowed, wantNext: true, wantStatus: http.StatusOK},
		{name: "allowed origin", origins: []string{allowed}, method: http.MethodGet, path: apiPath, origin: allowed, wantNext: true, wantStatus: http.StatusOK, wantAllow: allowed, wantVary: true},
		{name: "disallowed origin", origins: []string{allowed}, method: http.MethodGet, path: apiPath, origin: other, wantNext: true, wantStatus: http.StatusOK, wantVary: true},
		{name: "wildcard", origins: []string{"*"}, method: http.MethodGet, path: apiPath, origin: other, wantNext: true, wantStatus: http.StatusOK, wantAllow: "*", wantVary: true},
		{name: "no origin header", origins: []string{allowed}, method: http.MethodGet, path: apiPath, wantNext: true, wantStatus: http.StatusOK, wantVary: true},
		{name: "allowed preflight", origins: []string{allowed}, method: http.MethodOptions, path: apiPath, origin: allowed, requestMethod: http.MethodPut, wantStatus: http.StatusNoContent, wantAllow: allowed, wantMethods: true, wantVary: true},
		{name: "disallowed preflight", origins: []string{allowed}, method: http.MethodOptions, path: apiPath, origin: other, requestMethod: http.MethodPut, wantNext: true, wantStatus: http.StatusOK, wantVary: true},
		{name: "plain options passes through", origins: []string{allowed}, method: http.MethodOptions, path: apiPath, origin: allowed, wantNext: true, wantStatus: http.StatusOK, wantAllow: allowed, wantVary: true},
		{name: "excluded exact path", origins: []string{allowed}, method: http.MethodPost, path: "/login", origin: allowed, wantNext: true, wantStatus: http.StatusOK},
		{name: "excluded sub path", origins: []string{allowed}, method: http.MethodGet, path: "/login/oidc/callback", origin: allowed, wantNext: true, wantStatus: http.StatusOK},
		{name: "excluded ui", origins: []string{allowed}, method: http.MethodGet, path: "/ui/maps", origin: allowed, wantNext: true, wantStatus: http.StatusOK},
		{name: "excluded preflight not answered", origins: []string{allowed}, method: http.MethodOptions, path: "/refresh", origin: allowed, requestMethod: http.MethodPost, wantNext: true, wantStatus: http.StatusOK},
		{name: "exclusion is segment aware", origins: []string{allowed}, method: http.MethodGet, path: "/loginx", origin: allowed, wantNext: true, wantStatus: http.StatusOK, wantAllow: allowed, wantVary: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				nextCalled = true

				w.WriteHeader(http.StatusOK)
			})

			r := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}

			if tt.requestMethod != "" {
				r.Header.Set("Access-Control-Request-Method", tt.requestMethod)
			}

			w := httptest.NewRecorder()
			CORS(tt.origins, excluded, next).ServeHTTP(w, r)

			if nextCalled != tt.wantNext {
				t.Errorf("next called = %v, want %v", nextCalled, tt.wantNext)
			}

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}

			if got := w.Header().Get("Access-Control-Allow-Origin"); got != tt.wantAllow {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tt.wantAllow)
			}

			// Never for "*", which would let any site use a client certificate.
			wantCredentials := ""
			if tt.wantAllow == allowed {
				wantCredentials = "true"
			}

			if got := w.Header().Get("Access-Control-Allow-Credentials"); got != wantCredentials {
				t.Errorf("Access-Control-Allow-Credentials = %q, want %q", got, wantCredentials)
			}

			if got := w.Header().Get("Access-Control-Allow-Methods") != ""; got != tt.wantMethods {
				t.Errorf("Access-Control-Allow-Methods set = %v, want %v", got, tt.wantMethods)
			}

			if got := w.Header().Get("Vary") == "Origin"; got != tt.wantVary {
				t.Errorf("Vary: Origin set = %v, want %v", got, tt.wantVary)
			}
		})
	}
}

// A browser client of the resumable upload sends Upload-Offset and has to
// read the Upload-* headers and Location back.
func TestCORSResumableUploadHeaders(t *testing.T) {
	t.Parallel()

	const origin = "https://app.example.com"

	tests := []struct {
		name   string
		method string
		header string
		want   []string
	}{
		{name: "preflight allows Upload-Offset", method: http.MethodOptions, header: "Access-Control-Allow-Headers", want: []string{"Upload-Offset"}},
		{name: "preflight allows PATCH", method: http.MethodOptions, header: "Access-Control-Allow-Methods", want: []string{"PATCH"}},
		{
			name: "response exposes upload headers", method: http.MethodGet, header: "Access-Control-Expose-Headers",
			want: []string{"Location", "Upload-Offset", "Upload-Length", "Upload-Expires"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), tt.method, "/maps/x/uploads/y", nil)
			r.Header.Set("Origin", origin)
			r.Header.Set("Access-Control-Request-Method", http.MethodPatch)

			w := httptest.NewRecorder()
			CORS([]string{origin}, nil, http.NotFoundHandler()).ServeHTTP(w, r)

			got := w.Header().Get(tt.header)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("%s = %q, want it to contain %q", tt.header, got, want)
				}
			}
		})
	}
}
