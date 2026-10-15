package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"nilswitt.dev/tileserve-go/internal/store"
)

// fakeMCPTokens resolves goodMCPToken to testUsername and fails
// brokenMCPToken with a lookup error; anything else is invalid.
type fakeMCPTokens struct{}

const (
	goodMCPToken   = store.MCPTokenPrefix + "good"
	brokenMCPToken = store.MCPTokenPrefix + "broken"
)

func (fakeMCPTokens) ResolveMCPToken(_ context.Context, token string) (string, error) {
	switch token {
	case goodMCPToken:
		return testUsername, nil
	case brokenMCPToken:
		return "", errors.New("db down")
	default:
		return "", store.ErrInvalidMCPToken
	}
}

func TestMCPTokenMiddleware(t *testing.T) {
	t.Parallel()

	// next reports who it served; otherwise marks the fallback path.
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("next:" + UsernameFromContext(r.Context())))
	})
	otherwise := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("otherwise"))
	})
	h := MCPTokenMiddleware(fakeMCPTokens{}, next, otherwise)

	tests := []struct {
		name       string
		header     string
		query      string
		wantStatus int
		wantBody   string
	}{
		{name: "valid mcp token", header: "Bearer " + goodMCPToken, wantStatus: http.StatusOK, wantBody: "next:" + testUsername},
		{name: "invalid mcp token", header: "Bearer " + store.MCPTokenPrefix + "nope", wantStatus: http.StatusUnauthorized, wantBody: "invalid or expired token\n"},
		{name: "lookup failure", header: "Bearer " + brokenMCPToken, wantStatus: http.StatusInternalServerError, wantBody: "failed to check token\n"},
		{name: "jwt goes to the regular auth", header: "Bearer eyJhbGciOiJIUzI1NiJ9.e30.x", wantStatus: http.StatusOK, wantBody: "otherwise"},
		{name: "no token goes to the regular auth", wantStatus: http.StatusOK, wantBody: "otherwise"},
		{name: "mcp token in the query isn't accepted", query: "?token=" + goodMCPToken, wantStatus: http.StatusOK, wantBody: "otherwise"},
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
