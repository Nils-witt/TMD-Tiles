package access_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/access"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/store"
)

func TestPrincipalFromContext(t *testing.T) {
	t.Parallel()

	keyID := uuid.New()
	token := store.ResolvedMCPToken{ID: uuid.New(), Username: userAlice}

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
		{"mcp token", func(ctx context.Context) context.Context { return auth.ContextWithMCPToken(ctx, token) }, userAlice, uuid.NullUUID{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := access.PrincipalFromContext(tt.ctx(t.Context()))

			if p.Username != tt.username || p.APIKeyID != tt.apiKey || (p.MCPToken != nil) != tt.withToken {
				t.Errorf("PrincipalFromContext() = %+v, want username %q, api key %v, mcp token: %v", p, tt.username, tt.apiKey, tt.withToken)
			}

			if tt.withToken && p.MCPToken.ID != token.ID {
				t.Errorf("MCPToken.ID = %v, want %v", p.MCPToken.ID, token.ID)
			}
		})
	}
}
