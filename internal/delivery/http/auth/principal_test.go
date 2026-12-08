package auth_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-kit/tokens/mcptoken"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestPrincipalFromContext(t *testing.T) {
	t.Parallel()

	keyID := uuid.New()
	listed := uuid.New()
	token := mcptoken.Token{ID: "t1", Scopes: []string{domain.MapScope(listed)}}

	tests := []struct {
		name      string
		ctx       func(context.Context) context.Context
		username  string
		apiKey    uuid.NullUUID
		withToken bool
	}{
		{"anonymous", func(ctx context.Context) context.Context { return ctx }, "", uuid.NullUUID{}, false},
		{"login token", login(userAlice), userAlice, uuid.NullUUID{}, false},
		{"api key", viaAPIKey(userAlice, keyID), userAlice, uuid.NullUUID{UUID: keyID, Valid: true}, false},
		{"mcp token", func(ctx context.Context) context.Context { return auth.ContextWithMCPToken(ctx, userAlice, token) }, userAlice, uuid.NullUUID{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := auth.PrincipalFromContext(tt.ctx(t.Context()))

			if p.Username != tt.username || p.APIKeyID != tt.apiKey || (p.MCPGrants != nil) != tt.withToken {
				t.Errorf("PrincipalFromContext() = %+v, want username %q, api key %v, mcp token: %v", p, tt.username, tt.apiKey, tt.withToken)
			}

			if tt.withToken && !p.MCPGrants.MapAllowed(listed) {
				t.Errorf("MCPGrants = %+v, want map %v allowed", p.MCPGrants, listed)
			}
		})
	}
}

const userAlice = "alice"

func login(username string) func(context.Context) context.Context {
	return func(ctx context.Context) context.Context { return auth.ContextWithUsername(ctx, username) }
}

func viaAPIKey(username string, key uuid.UUID) func(context.Context) context.Context {
	return func(ctx context.Context) context.Context {
		return auth.ContextWithAPIKeyID(auth.ContextWithUsername(ctx, username), key)
	}
}
