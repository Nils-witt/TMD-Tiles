package webserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/auth"
)

// TestAdminOnlyRefusesAPIKeys needs no store: an API-key request is refused
// before the user's permissions are looked up, whoever the key belongs to.
func TestAdminOnlyRefusesAPIKeys(t *testing.T) {
	t.Parallel()

	ctx := auth.ContextWithAPIKeyID(auth.ContextWithUsername(t.Context(), "admin"), uuid.New())
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/users/local", nil)
	w := httptest.NewRecorder()

	called := false

	AdminOnly(nil, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(w, r)

	if called {
		t.Error("AdminOnly served an API-key request")
	}

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
	}
}
