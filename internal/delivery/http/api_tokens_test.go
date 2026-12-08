package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler"
	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/store"
)

// mapsPath is the plainest route a token reaches.
const mapsPath = "/maps"

// fakeAccessTokens stands in for the provider's access tokens: each maps to
// its user.
type fakeAccessTokens map[string]string

func (f fakeAccessTokens) AuthenticateAccessToken(_ context.Context, raw string) (auth.AccessToken, bool, error) {
	username, ok := f[raw]

	return auth.AccessToken{Username: username}, ok, nil
}

// apiTokenEnv is a route table on a real store, with an admin and a regular
// user, each with an access token and an API token.
type apiTokenEnv struct {
	handler http.Handler

	admin, user                 string
	adminLogin, userLogin       string
	adminAPIToken, userAPIToken string
}

// newAPITokenEnv skips unless TEST_DATABASE_URL points at a throwaway Postgres,
// like the store's integration tests.
func newAPITokenEnv(t *testing.T) apiTokenEnv {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}

	st, err := store.NewStore(t.Context(), dsn)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	t.Cleanup(st.Close)

	if err := st.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var env apiTokenEnv

	env.admin, env.adminAPIToken = mustCreateTokenUser(t, st, store.Permissions{IsAdmin: true, CanCreate: true})
	env.user, env.userAPIToken = mustCreateTokenUser(t, st, store.Permissions{})
	env.adminLogin, env.userLogin = "access-token-of-"+env.admin, "access-token-of-"+env.user

	accessTokens := fakeAccessTokens{env.adminLogin: env.admin, env.userLogin: env.user}
	env.handler = New(Deps{Store: st, AccessTokens: accessTokens, Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New()})

	return env
}

// mustCreateTokenUser returns an OIDC user with perms and an API token of
// theirs.
func mustCreateTokenUser(t *testing.T, st *store.Store, perms store.Permissions) (username, apiToken string) {
	t.Helper()

	u, err := st.CreateOIDCUser(t.Context(), "tok-"+uuid.NewString()[:8], "https://issuer.test", uuid.NewString())
	if err != nil {
		t.Fatalf("CreateOIDCUser: %v", err)
	}

	if _, err := st.UpdateUser(t.Context(), u.Username, perms); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	_, apiToken, err = st.CreateAPIToken(t.Context(), u.Username, store.APITokenSpec{Name: "test", CreatedBy: u.Username})
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	return u.Username, apiToken
}

// do sends a request authenticated by bearer, in the header, or as ?token= if
// inQuery is set.
func (e apiTokenEnv) do(t *testing.T, method, path, bearer string, inQuery bool, body string) *httptest.ResponseRecorder {
	t.Helper()

	if inQuery {
		path += "?token=" + bearer
	}

	r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}

	if bearer != "" && !inQuery {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}

	w := httptest.NewRecorder()
	e.handler.ServeHTTP(w, r)

	return w
}

// TestAPITokenReach checks where an admin's API token works: like its owner on
// regular routes, never on admin routes, token management or /mcp. The user's
// token shows that a permission the owner lacks stays out of reach.
func TestAPITokenReach(t *testing.T) {
	t.Parallel()

	env := newAPITokenEnv(t)

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		useLogin   bool
		asUser     bool
		inQuery    bool
		wantStatus int
	}{
		{name: "lists maps", method: http.MethodGet, path: mapsPath, wantStatus: http.StatusOK},
		{name: "user token can't create maps without the permission", method: http.MethodPost, path: mapsPath, body: `{"name":"from-user-token"}`, asUser: true, wantStatus: http.StatusForbidden},
		{name: "lists maps with query token", method: http.MethodGet, path: mapsPath, inQuery: true, wantStatus: http.StatusOK},
		{name: "creates a map", method: http.MethodPost, path: mapsPath, body: `{"name":"from-api-token"}`, wantStatus: http.StatusCreated},
		{name: "admin route refused", method: http.MethodGet, path: "/users", wantStatus: http.StatusForbidden},
		{name: "admin route works for the owner's login", method: http.MethodGet, path: "/users", useLogin: true, wantStatus: http.StatusOK},
		{name: "can't create api tokens", method: http.MethodPost, path: "/api-tokens", body: `{"name":"x"}`, wantStatus: http.StatusForbidden},
		{name: "can't list api tokens", method: http.MethodGet, path: "/api-tokens", wantStatus: http.StatusForbidden},
		{name: "can't list mcp tokens", method: http.MethodGet, path: "/mcp-tokens", wantStatus: http.StatusForbidden},
		{name: "can't issue tokens for users", method: http.MethodPost, path: "/users/someone/api-tokens", body: `{"name":"x"}`, wantStatus: http.StatusForbidden},
		{name: "not accepted on mcp", method: http.MethodPost, path: "/mcp", body: `{}`, wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bearer := env.adminAPIToken

			switch {
			case tt.useLogin:
				bearer = env.adminLogin
			case tt.asUser:
				bearer = env.userAPIToken
			}

			if w := env.do(t, tt.method, tt.path, bearer, tt.inQuery, tt.body); w.Code != tt.wantStatus {
				t.Errorf("%s %s = %d (%s), want %d", tt.method, tt.path, w.Code, strings.TrimSpace(w.Body.String()), tt.wantStatus)
			}
		})
	}
}

// TestAPITokenActsAsOwner checks that a token's permissions are its owner's,
// whether the owner or an admin issued it.
func TestAPITokenActsAsOwner(t *testing.T) {
	t.Parallel()

	env := newAPITokenEnv(t)

	w := env.do(t, http.MethodPost, "/users/"+env.user+"/api-tokens", env.adminLogin, false, `{"name":"issued by admin"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("admin issuing a token = %d (%s), want 201", w.Code, w.Body.String())
	}

	var issued struct {
		Token     string `json:"token"`
		Username  string `json:"username"`
		CreatedBy string `json:"createdBy"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &issued); err != nil {
		t.Fatalf("decode created token: %v", err)
	}

	if issued.Username != env.user || issued.CreatedBy != env.admin {
		t.Errorf("issued token of %q by %q, want of %q by %q", issued.Username, issued.CreatedBy, env.user, env.admin)
	}

	tests := []struct {
		name         string
		token        string
		wantUsername string
		wantAdmin    bool
	}{
		{name: "admin's own token", token: env.adminAPIToken, wantUsername: env.admin, wantAdmin: true},
		{name: "user's own token", token: env.userAPIToken, wantUsername: env.user},
		{name: "token an admin issued for the user", token: issued.Token, wantUsername: env.user},
		{name: "user's access token", token: env.userLogin, wantUsername: env.user},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := env.do(t, http.MethodGet, "/permissions/me", tt.token, false, "")
			if w.Code != http.StatusOK {
				t.Fatalf("GET /permissions/me = %d (%s), want 200", w.Code, w.Body.String())
			}

			var perms handler.CurrentPermissions
			if err := json.Unmarshal(w.Body.Bytes(), &perms); err != nil {
				t.Fatalf("decode permissions: %v", err)
			}

			if perms.Username != tt.wantUsername {
				t.Errorf("username = %q, want %q", perms.Username, tt.wantUsername)
			}

			if perms.IsAdmin != tt.wantAdmin {
				t.Errorf("isAdmin = %v, want %v", perms.IsAdmin, tt.wantAdmin)
			}
		})
	}
}

type createdTestAPIToken struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Hint  string `json:"hint"`
	Token string `json:"token"`
}

// mustCreateOwnAPIToken creates a token through POST /api-tokens with login.
func (e apiTokenEnv) mustCreateOwnAPIToken(t *testing.T, login, name string) createdTestAPIToken {
	t.Helper()

	w := e.do(t, http.MethodPost, "/api-tokens", login, false, `{"name":"  `+name+`  "}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST /api-tokens = %d (%s), want 201", w.Code, w.Body.String())
	}

	var created createdTestAPIToken
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created token: %v", err)
	}

	hintTail := strings.TrimPrefix(created.Hint, store.APITokenPrefix+"…")
	if created.Name != name || !strings.HasPrefix(created.Token, store.APITokenPrefix) || !strings.HasSuffix(created.Token, hintTail) {
		t.Fatalf("created token %+v is malformed", created)
	}

	return created
}

// TestAPITokenSelfServiceLifecycle creates, lists and revokes a token through
// the routes a signed-in user has.
func TestAPITokenSelfServiceLifecycle(t *testing.T) {
	t.Parallel()

	env := newAPITokenEnv(t)
	created := env.mustCreateOwnAPIToken(t, env.userLogin, "ci")

	if w := env.do(t, http.MethodGet, mapsPath, created.Token, false, ""); w.Code != http.StatusOK {
		t.Fatalf("new token on GET /maps = %d, want 200", w.Code)
	}

	listings := []struct {
		name       string
		path       string
		login      string
		wantStatus int
	}{
		{name: "own list", path: "/api-tokens", login: env.userLogin, wantStatus: http.StatusOK},
		{name: "admin's view of the user", path: "/users/" + env.user + "/api-tokens", login: env.adminLogin, wantStatus: http.StatusOK},
		{name: "non-admin's view of someone else", path: "/users/" + env.admin + "/api-tokens", login: env.userLogin, wantStatus: http.StatusForbidden},
	}

	for _, l := range listings {
		w := env.do(t, http.MethodGet, l.path, l.login, false, "")
		body := w.Body.String()

		listed := strings.Contains(body, created.ID) && !strings.Contains(body, created.Token)
		if w.Code != l.wantStatus || (l.wantStatus == http.StatusOK && !listed) {
			t.Errorf("%s: GET %s = %d %s, want %d listing the token without its secret", l.name, l.path, w.Code, body, l.wantStatus)
		}
	}

	if w := env.do(t, http.MethodDelete, "/api-tokens/"+created.ID, env.userLogin, false, ""); w.Code != http.StatusNoContent {
		t.Fatalf("DELETE /api-tokens/{id} = %d (%s), want 204", w.Code, w.Body.String())
	}

	rejected := []struct {
		name    string
		token   string
		inQuery bool
	}{
		{name: "revoked token in header", token: created.Token},
		{name: "revoked token in query", token: created.Token, inQuery: true},
		{name: "unknown token", token: store.APITokenPrefix + "unknown"},
	}

	for _, r := range rejected {
		if w := env.do(t, http.MethodGet, mapsPath, r.token, r.inQuery, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("%s on GET /maps = %d, want 401", r.name, w.Code)
		}
	}
}
