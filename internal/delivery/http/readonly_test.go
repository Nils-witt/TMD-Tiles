package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/buildinfo"
	"nilswitt.dev/tmd-kit/health"
	"nilswitt.dev/tmd-kit/instance"

	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

func TestReadOnlyCache(t *testing.T) {
	t.Parallel()

	h := New(Deps{
		Ready: health.NewReadiness("i1"), Status: health.NewStatus(buildinfo.Get(), "i1"),
		Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(), CORSAllowedOrigins: []string{"*"}, ReadOnly: true,
		Replica: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }),
	})

	for _, tt := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, mapsPath, http.StatusUnauthorized},
		{http.MethodPost, mapsPath, http.StatusForbidden},
		{http.MethodDelete, mapsPath + "/" + uuid.NewString(), http.StatusForbidden},
		{http.MethodPost, mcpPath, http.StatusForbidden},
		{http.MethodPost, "/login/oidc/backchannel-logout", http.StatusForbidden},
		{http.MethodGet, instance.Path + "/batches", http.StatusTeapot},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, http.NoBody)
		req.Header.Set("Origin", "https://spa.example")
		h.ServeHTTP(rec, req)

		if rec.Code != tt.want {
			t.Errorf("%s %s = %d, want %d", tt.method, tt.path, rec.Code, tt.want)
		}

		// Without it a browser reports a network error, not the reason.
		if tt.want == http.StatusForbidden && rec.Header().Get("Access-Control-Allow-Origin") == "" {
			t.Errorf("%s %s is refused without CORS headers", tt.method, tt.path)
		}
	}
}
