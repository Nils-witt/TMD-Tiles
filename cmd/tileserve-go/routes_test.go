package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/events"
)

// TestRegisterRoutes builds the real route table. http.ServeMux panics at
// registration on two patterns that conflict, so merely constructing it
// guards every route (including GET /ws next to the "/" SPA catch-all)
// against an ambiguity introduced by a new registration. No handler runs, so
// no database is needed.
func TestRegisterRoutes(t *testing.T) {
	t.Parallel()

	spaHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Matched", "spa")
	})

	mux := registerRoutes(nil, &ApplicationConfig{}, []byte("secret"), nil, nil, nil, nil, events.NewHub(), spaHandler, uuid.New())

	// Both are answered before any handler needing a store runs: the SPA
	// catch-all for an unknown path, and the auth guard for /ws without a
	// token (which must not fall through to the SPA).
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/some/spa/route", nil))

	if got := rec.Header().Get("X-Matched"); got != "spa" {
		t.Errorf("unknown path matched %q, want the SPA handler", got)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ws", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /ws without a token = %d, want 401", rec.Code)
	}

	if rec.Header().Get("X-Matched") == "spa" {
		t.Error("GET /ws fell through to the SPA handler")
	}
}
