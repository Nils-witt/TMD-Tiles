package httputil

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORS(t *testing.T) {
	t.Parallel()

	const (
		allowed = "https://app.example.com"
		other   = "https://evil.example.com"
		apiPath = "/maps"
	)

	excluded := []string{"/login", "/refresh", "/auth/methods", "/ui"}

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

			if got := w.Header().Get("Access-Control-Allow-Methods") != ""; got != tt.wantMethods {
				t.Errorf("Access-Control-Allow-Methods set = %v, want %v", got, tt.wantMethods)
			}

			if got := w.Header().Get("Vary") == "Origin"; got != tt.wantVary {
				t.Errorf("Vary: Origin set = %v, want %v", got, tt.wantVary)
			}
		})
	}
}
