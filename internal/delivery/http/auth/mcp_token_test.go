package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"nilswitt.dev/tmd-kit/tokens"
	"nilswitt.dev/tmd-kit/tokens/mcptoken"
)

// fakeMCPTokens resolves goodMCPToken to a token of testUsername and fails
// brokenMCPToken with a lookup error; anything else is invalid.
type fakeMCPTokens struct{}

const (
	testMCPPrefix  = "tmd_tiles_mcp_"
	goodMCPToken   = testMCPPrefix + "good"
	brokenMCPToken = testMCPPrefix + "broken"

	errMCPTokenRequired = "an mcp token is required\n" //nolint:gosec // G101: a response body, not a credential
)

func (fakeMCPTokens) AuthenticateMCPToken(_ context.Context, token string) (string, mcptoken.Token, error) {
	switch token {
	case goodMCPToken:
		return testUsername, mcptoken.Token{ID: "t1", Owner: "sub-1", Scopes: []string{"maps:create"}}, nil
	case brokenMCPToken:
		return "", mcptoken.Token{}, errors.New("db down")
	default:
		return "", mcptoken.Token{}, tokens.ErrUnauthenticated
	}
}

func TestMCPTokenMiddleware(t *testing.T) {
	t.Parallel()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := MCPTokenFromContext(r.Context())
		_, _ = fmt.Fprintf(w, "next:%s:%s:%v:%v", UsernameFromContext(r.Context()), token.ID, token.Scopes, IsDelegatedCredential(r.Context()))
	})
	h := MCPTokenMiddleware(fakeMCPTokens{}, next)

	tests := []struct {
		name       string
		header     string
		query      string
		wantStatus int
		wantBody   string
	}{
		{name: "valid mcp token", header: "Bearer " + goodMCPToken, wantStatus: http.StatusOK, wantBody: "next:" + testUsername + ":t1:[maps:create]:false"},
		{name: "invalid mcp token", header: "Bearer " + testMCPPrefix + "nope", wantStatus: http.StatusUnauthorized, wantBody: "invalid or expired token\n"},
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
