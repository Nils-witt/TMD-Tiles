package http

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/google/uuid"
	kitauth "nilswitt.dev/tmd-kit/auth"
	"nilswitt.dev/tmd-kit/buildinfo"
	"nilswitt.dev/tmd-kit/health"

	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

// TestNew catches conflicting routes, which make Gin panic at
// registration. No handler runs, so no database is needed.
func TestNew(t *testing.T) {
	t.Parallel()

	spaHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Matched", "spa")
	})

	handler := New(Deps{
		Ready:      health.NewReadiness("test"),
		Status:     health.NewStatus(buildinfo.Info{Version: "v1.0.0"}, "test"),
		Hub:        events.NewHub(),
		SPA:        spaHandler,
		ServerUUID: uuid.New(),
	})

	// Both are answered before any handler needing a store runs. /ws without a
	// token must not fall through to the SPA.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/some/spa/route", nil))

	if got := rec.Header().Get("X-Matched"); got != "spa" {
		t.Errorf("unknown path matched %q, want the SPA handler", got)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ws", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /ws without a token = %d, want 401", rec.Code)
	}

	if rec.Header().Get("X-Matched") == "spa" {
		t.Error("GET /ws fell through to the SPA handler")
	}
}

// TestNewServesProbes checks that tmd-kit's probes answer without a token.
func TestNewServesProbes(t *testing.T) {
	t.Parallel()

	handler := New(Deps{
		Ready:      health.NewReadiness("test"),
		Status:     health.NewStatus(buildinfo.Info{Version: "v1.0.0"}, "test"),
		Hub:        events.NewHub(),
		SPA:        http.NotFoundHandler(),
		ServerUUID: uuid.New(),
	})

	for _, path := range []string{health.LivePath, "/ready", "/api/status"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d, want 200", path, rec.Code)
			}
		})
	}
}

// TestAuthFailuresLimited tries made-up tokens wherever one is taken. On the
// tile files, which also serve without a token, they must be refused too, or
// they would count as accepted.
func TestAuthFailuresLimited(t *testing.T) {
	t.Parallel()

	tile := mapsPath + "/" + uuid.NewString() + "/version/1"

	for _, path := range []string{mapsPath, "/ws", mcpPath, tile, tile + "/1/2/3.png"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			handler := New(Deps{
				Ready: health.NewReadiness("test"), Status: health.NewStatus(buildinfo.Get(), "test"),
				Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(),
				AccessTokens: fakeAccessTokens{},
				AuthFailures: kitauth.NewFailureLimiter(kitauth.FailureConfig{PerMinute: 2}, func(*http.Request) (netip.Addr, bool) {
					return netip.MustParseAddr("203.0.113.7"), true
				}),
			})

			for i, want := range []int{http.StatusUnauthorized, http.StatusUnauthorized, http.StatusTooManyRequests} {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
				req.Header.Set("Authorization", "Bearer guess-"+string(rune('1'+i)))

				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)

				if rec.Code != want {
					t.Errorf("guess %d = %d (%s), want %d", i+1, rec.Code, rec.Body, want)
				}
			}
		})
	}
}
