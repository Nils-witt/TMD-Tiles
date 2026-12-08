package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/tokens"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/usecase"
)

// credentialContexts are the ways a request can be authenticated, for the
// guard that refuses delegated credentials.
var credentialContexts = []struct {
	name        string
	ctx         func(context.Context) context.Context
	isDelegated bool
}{
	{name: "login token", ctx: func(ctx context.Context) context.Context { return ctx }},
	{name: "api key", ctx: func(ctx context.Context) context.Context { return auth.ContextWithAPIKeyID(ctx, uuid.New()) }, isDelegated: true},
	{name: "api token", ctx: func(ctx context.Context) context.Context {
		return auth.ContextWithAPIToken(ctx, "admin", tokens.Token{ID: uuid.NewString(), Owner: "sub-admin"})
	}, isDelegated: true},
	{name: "read-only access token", ctx: func(ctx context.Context) context.Context {
		return auth.ContextWithAccessToken(ctx, usecase.AccessToken{Username: "admin", ReadOnly: true})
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
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/users", nil)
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
