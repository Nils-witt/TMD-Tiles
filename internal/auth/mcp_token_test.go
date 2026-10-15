package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"nilswitt.dev/tileserve-go/internal/store"
)

// fakeMCPTokens resolves goodMCPToken to a token of testUsername and fails
// brokenMCPToken with a lookup error; anything else is invalid.
type fakeMCPTokens struct{}

const (
	goodMCPToken   = store.MCPTokenPrefix + "good"
	brokenMCPToken = store.MCPTokenPrefix + "broken"

	// errMCPTokenRequired is the response to a request without an MCP token.
	errMCPTokenRequired = "an mcp token is required\n" //nolint:gosec // G101: a response body, not a credential
)

func (fakeMCPTokens) ResolveMCPToken(_ context.Context, token string) (store.ResolvedMCPToken, error) {
	switch token {
	case goodMCPToken:
		return store.ResolvedMCPToken{Username: testUsername, Grants: store.MCPTokenGrants{CreateMaps: true}}, nil
	case brokenMCPToken:
		return store.ResolvedMCPToken{}, errors.New("db down")
	default:
		return store.ResolvedMCPToken{}, store.ErrInvalidMCPToken
	}
}

func TestMCPTokenMiddleware(t *testing.T) {
	t.Parallel()

	// next reports who it served and whether the token's grants came along.
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := MCPTokenFromContext(r.Context())
		_, _ = fmt.Fprintf(w, "next:%s:%v", UsernameFromContext(r.Context()), token.Grants.CreateMaps)
	})
	h := MCPTokenMiddleware(fakeMCPTokens{}, next)

	tests := []struct {
		name       string
		header     string
		query      string
		wantStatus int
		wantBody   string
	}{
		{name: "valid mcp token", header: "Bearer " + goodMCPToken, wantStatus: http.StatusOK, wantBody: "next:" + testUsername + ":true"},
		{name: "invalid mcp token", header: "Bearer " + store.MCPTokenPrefix + "nope", wantStatus: http.StatusUnauthorized, wantBody: "invalid or expired token\n"},
		{name: "lookup failure", header: "Bearer " + brokenMCPToken, wantStatus: http.StatusInternalServerError, wantBody: "failed to check token\n"},
		{name: "jwt is refused", header: "Bearer eyJhbGciOiJIUzI1NiJ9.e30.x", wantStatus: http.StatusUnauthorized, wantBody: errMCPTokenRequired},
		{name: "no token is refused", wantStatus: http.StatusUnauthorized, wantBody: errMCPTokenRequired},
		{name: "mcp token in the query isn't accepted", query: "?token=" + goodMCPToken, wantStatus: http.StatusUnauthorized, wantBody: errMCPTokenRequired},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp"+tc.query, http.NoBody)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus || rec.Body.String() != tc.wantBody {
				t.Errorf("got %d %q, want %d %q", rec.Code, rec.Body.String(), tc.wantStatus, tc.wantBody)
			}
		})
	}
}
