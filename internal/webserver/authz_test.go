package webserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/store"
)

// credentialContexts are the ways a request can be authenticated, for the
// guards that refuse API keys and API tokens.
var credentialContexts = []struct {
	name        string
	ctx         func(context.Context) context.Context
	isDelegated bool
}{
	{name: "login token", ctx: func(ctx context.Context) context.Context { return ctx }},
	{name: "api key", ctx: func(ctx context.Context) context.Context { return auth.ContextWithAPIKeyID(ctx, uuid.New()) }, isDelegated: true},
	{name: "api token", ctx: func(ctx context.Context) context.Context {
		return auth.ContextWithAPIToken(ctx, store.ResolvedAPIToken{ID: uuid.New(), Username: "admin"})
	}, isDelegated: true},
}

// TestAdminOnlyRefusesDelegatedCredentials needs no store: such a request is
// refused before the user's permissions are looked up, whoever it belongs to.
func TestAdminOnlyRefusesDelegatedCredentials(t *testing.T) {
	t.Parallel()

	for _, tt := range credentialContexts {
		if !tt.isDelegated {
			continue
		}

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.ctx(auth.ContextWithUsername(t.Context(), "admin"))
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/users/local", nil)
			w := httptest.NewRecorder()

			called := false

			AdminOnly(nil, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(w, r)

			if called {
				t.Error("AdminOnly served the request")
			}

			if w.Code != http.StatusForbidden {
				t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
			}
		})
	}
}

func TestRequireInteractiveCaller(t *testing.T) {
	t.Parallel()

	for _, tt := range credentialContexts {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			wantOK, wantCode := true, http.StatusOK
			if tt.isDelegated {
				wantOK, wantCode = false, http.StatusForbidden
			}

			ctx := tt.ctx(auth.ContextWithUsername(t.Context(), "alice"))
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api-tokens", http.NoBody)

			if got := requireInteractiveCaller(rec, req); got != wantOK || rec.Code != wantCode {
				t.Errorf("got %v with status %d, want %v with %d", got, rec.Code, wantOK, wantCode)
			}
		})
	}
}
