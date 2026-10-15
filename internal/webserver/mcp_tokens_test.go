package webserver

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/store"
)

func TestValidateMCPTokenRequest(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)

	tests := []struct {
		name     string
		req      mcpTokenRequest
		wantName string
		wantErr  error
	}{
		{name: "name is trimmed", req: mcpTokenRequest{Name: "  laptop  "}, wantName: "laptop"},
		{name: "future expiry", req: mcpTokenRequest{Name: "ci", ExpiresAt: &future}, wantName: "ci"},
		{name: "blank name", req: mcpTokenRequest{Name: "   "}, wantErr: errMCPTokenNameRequired},
		{name: "name at the limit", req: mcpTokenRequest{Name: strings.Repeat("ä", maxMCPTokenNameLen)}, wantName: strings.Repeat("ä", maxMCPTokenNameLen)},
		{name: "name over the limit", req: mcpTokenRequest{Name: strings.Repeat("a", maxMCPTokenNameLen+1)}, wantErr: errMCPTokenNameTooLong},
		{name: "expiry now", req: mcpTokenRequest{Name: "x", ExpiresAt: &now}, wantErr: errMCPTokenExpiryPast},
		{name: "map list at the limit", req: mcpTokenRequest{Name: "x", Grants: store.MCPTokenGrants{MapIDs: make([]uuid.UUID, maxMCPTokenMaps)}}, wantName: "x"},
		{name: "map list over the limit", req: mcpTokenRequest{Name: "x", Grants: store.MCPTokenGrants{MapIDs: make([]uuid.UUID, maxMCPTokenMaps+1)}}, wantErr: errMCPTokenTooManyMaps},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := validateMCPTokenRequest(tc.req, now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}

			if err == nil && got.Name != tc.wantName {
				t.Errorf("name = %q, want %q", got.Name, tc.wantName)
			}
		})
	}
}

func TestDescribeMCPTokenGrants(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		grants   store.MCPTokenGrants
		expected string
	}{
		{
			name:     "nothing granted",
			grants:   store.MCPTokenGrants{},
			expected: "maps=--- layers=--- geoObjects=--- createMaps=false allMaps=false mapIds=0",
		},
		{
			name: "mixed grants",
			grants: store.MCPTokenGrants{
				Maps:       store.MCPTokenAccess{Read: true, Write: true},
				GeoObjects: store.MCPTokenAccess{Read: true, Delete: true},
				CreateMaps: true,
				MapIDs:     []uuid.UUID{uuid.New(), uuid.New()},
			},
			expected: "maps=rw- layers=--- geoObjects=r-d createMaps=true allMaps=false mapIds=2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := describeMCPTokenGrants(tt.grants); got != tt.expected {
				t.Errorf("describeMCPTokenGrants() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestRequireInteractiveCaller(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		apiKey   bool
		wantOK   bool
		wantCode int
	}{
		{name: "login token", wantOK: true, wantCode: http.StatusOK},
		{name: "api key", apiKey: true, wantOK: false, wantCode: http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := auth.ContextWithUsername(t.Context(), "alice")
			if tc.apiKey {
				ctx = auth.ContextWithAPIKeyID(ctx, uuid.New())
			}

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/mcp-tokens", http.NoBody)

			if got := requireInteractiveCaller(rec, req); got != tc.wantOK || rec.Code != tc.wantCode {
				t.Errorf("got %v with status %d, want %v with %d", got, rec.Code, tc.wantOK, tc.wantCode)
			}
		})
	}
}
