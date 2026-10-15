package webserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/store"
)

func TestValidMapDescription(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		description string
		want        bool
	}{
		{"empty", "", true},
		{"at the cap", strings.Repeat("a", maxMapDescriptionLen), true},
		{"over the cap", strings.Repeat("a", maxMapDescriptionLen+1), false},
		{"multi-byte runes count once", strings.Repeat("ü", maxMapDescriptionLen), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := validMapDescription(tt.description); got != tt.want {
				t.Errorf("validMapDescription(%d runes) = %v, want %v", len([]rune(tt.description)), got, tt.want)
			}
		})
	}
}

func TestWriteStoreError(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("sentinel error")

	t.Run("sentinel error maps to its own status and message", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		writeStoreError(w, sentinel, sentinel, http.StatusNotFound, "not found", "internal failure")

		if w.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
		}

		if body := strings.TrimSpace(w.Body.String()); body != "not found" {
			t.Errorf("body = %q, want %q", body, "not found")
		}
	})

	t.Run("wrapped sentinel error still matches via errors.Is", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		wrapped := fmt.Errorf("context: %w", sentinel)
		writeStoreError(w, wrapped, sentinel, http.StatusBadRequest, "bad request", "internal failure")

		if w.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
		}
	})

	t.Run("other error falls back to 500", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		writeStoreError(w, errors.New("boom"), sentinel, http.StatusNotFound, "not found", "internal failure")

		if w.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
		}

		if body := strings.TrimSpace(w.Body.String()); body != "internal failure" {
			t.Errorf("body = %q, want %q", body, "internal failure")
		}
	})
}

// mcpTokenContext returns a context authenticated by an MCP token of alice
// with grants.
func mcpTokenContext(ctx context.Context, grants store.MCPTokenGrants) context.Context {
	return auth.ContextWithMCPToken(ctx, store.ResolvedMCPToken{ID: uuid.New(), Username: "alice", Grants: grants})
}

// The cases below never reach the store: a login token has no scope to look
// up, and an MCP token's map list travels in the context. So a nil store is
// enough, and would panic if a case did reach it.

func TestScopedMapAllowed(t *testing.T) {
	t.Parallel()

	listed, unlisted := uuid.New(), uuid.New()

	tests := []struct {
		name     string
		ctx      func(context.Context) context.Context
		mapID    uuid.UUID
		expected bool
	}{
		{
			name:     "login token",
			ctx:      func(ctx context.Context) context.Context { return auth.ContextWithUsername(ctx, "alice") },
			mapID:    unlisted,
			expected: true,
		},
		{
			name: "mcp token with the map listed",
			ctx: func(ctx context.Context) context.Context {
				return mcpTokenContext(ctx, store.MCPTokenGrants{MapIDs: []uuid.UUID{listed}})
			},
			mapID:    listed,
			expected: true,
		},
		{
			name: "mcp token without the map listed",
			ctx: func(ctx context.Context) context.Context {
				return mcpTokenContext(ctx, store.MCPTokenGrants{MapIDs: []uuid.UUID{listed}})
			},
			mapID:    unlisted,
			expected: false,
		},
		{
			name: "mcp token for all maps",
			ctx: func(ctx context.Context) context.Context {
				return mcpTokenContext(ctx, store.MCPTokenGrants{AllMaps: true})
			},
			mapID:    unlisted,
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.ctx(t.Context())

			got, err := scopedMapAllowed(ctx, nil, tt.mapID)
			if err != nil || got != tt.expected {
				t.Errorf("scopedMapAllowed() = %v, %v, want %v", got, err, tt.expected)
			}

			got, err = scopedMapVersionAllowed(ctx, nil, tt.mapID, "1")
			if err != nil || got != tt.expected {
				t.Errorf("scopedMapVersionAllowed() = %v, %v, want %v", got, err, tt.expected)
			}
		})
	}
}

func TestFilterMapsByScope(t *testing.T) {
	t.Parallel()

	a, b := store.MapRecord{UUID: uuid.New()}, store.MapRecord{UUID: uuid.New()}

	tests := []struct {
		name     string
		ctx      func(context.Context) context.Context
		expected []store.MapRecord
	}{
		{
			name:     "login token sees everything",
			ctx:      func(ctx context.Context) context.Context { return auth.ContextWithUsername(ctx, "alice") },
			expected: []store.MapRecord{a, b},
		},
		{
			name: "mcp token sees its listed maps",
			ctx: func(ctx context.Context) context.Context {
				return mcpTokenContext(ctx, store.MCPTokenGrants{MapIDs: []uuid.UUID{b.UUID}})
			},
			expected: []store.MapRecord{b},
		},
		{
			name:     "mcp token without maps sees none",
			ctx:      func(ctx context.Context) context.Context { return mcpTokenContext(ctx, store.MCPTokenGrants{}) },
			expected: []store.MapRecord{},
		},
		{
			name: "mcp token for all maps sees everything",
			ctx: func(ctx context.Context) context.Context {
				return mcpTokenContext(ctx, store.MCPTokenGrants{AllMaps: true})
			},
			expected: []store.MapRecord{a, b},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := filterMapsByScope(tt.ctx(t.Context()), nil, []store.MapRecord{a, b})
			if err != nil || !slices.Equal(got, tt.expected) {
				t.Errorf("filterMapsByScope() = %v, %v, want %v", got, err, tt.expected)
			}
		})
	}
}

func TestRequireMapAdminRefusesUnlistedMapForMCPToken(t *testing.T) {
	t.Parallel()

	ctx := mcpTokenContext(t.Context(), store.MCPTokenGrants{MapIDs: []uuid.UUID{uuid.New()}})
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodPut, "/maps/x/owner", http.NoBody)

	if requireMapAdmin(rec, req, nil, uuid.New()) || rec.Code != http.StatusForbidden {
		t.Errorf("got status %d, want the request refused with %d", rec.Code, http.StatusForbidden)
	}
}
