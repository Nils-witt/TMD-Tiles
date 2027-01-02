package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/oidcauth"
	"nilswitt.dev/tmd-kit/tokens/apitoken"
	"nilswitt.dev/tmd-kit/tokens/mcptoken"
	"nilswitt.dev/tmd-kit/tokens/tokenhttp"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/kittokens"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/usecase"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

const (
	// mapsPath is the plainest route a token reaches.
	mapsPath = "/maps"
	mcpPath  = "/mcp"

	testAdminGroup = "tiles-admins"

	apiTokensPath = "/api/tokens"
	mcpTokensPath = "/api/mcp-tokens" //nolint:gosec // G101: a route, not a credential
)

// fakeAccessTokens stands in for the provider's access tokens: each maps to
// who it authenticates.
type fakeAccessTokens map[string]usecase.AccessToken

func (f fakeAccessTokens) AuthenticateAccessToken(_ context.Context, raw string) (usecase.AccessToken, bool, error) {
	token, ok := f[raw]

	return token, ok, nil
}

// tokenUser is an OIDC account with an access token and an API token.
type tokenUser struct {
	username, subject string
	login, apiToken   string
}

// tokenEnv is a route table on a real store, with an admin (in the admin
// group) and a regular user.
type tokenEnv struct {
	handler  http.Handler
	st       *postgres.Store
	services kittokens.Services

	admin, user tokenUser
	// readOnlyLogin is a read-only issuer's access token of the admin.
	readOnlyLogin string
	// oldLogin is the admin's access token of a sign-in an hour ago.
	oldLogin string
}

// newTokenEnv skips unless TEST_DATABASE_URL points at a throwaway Postgres,
// like the store's integration tests.
func newTokenEnv(t *testing.T) tokenEnv {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}

	st, err := postgres.NewStore(t.Context(), dsn)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	t.Cleanup(st.Close)

	if err := st.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	services, err := kittokens.NewServices(st.Pool(), st, access.New(st).UserCanViewMapID, nil)
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}

	env := tokenEnv{st: st, services: services}
	env.admin = env.mustCreateTokenUser(t, domain.Permissions{IsAdmin: true, CanCreate: true})
	env.user = env.mustCreateTokenUser(t, domain.Permissions{})
	env.readOnlyLogin = "read-only-access-token-of-" + env.admin.username
	env.oldLogin = "old-access-token-of-" + env.admin.username

	now := time.Now()

	accessTokens := fakeAccessTokens{
		env.admin.login: {Username: env.admin.username, Principal: oidcauth.Principal{Subject: env.admin.subject, Groups: []string{testAdminGroup}, AuthTime: now}},
		env.oldLogin:    {Username: env.admin.username, Principal: oidcauth.Principal{Subject: env.admin.subject, AuthTime: now.Add(-time.Hour)}},
		env.user.login:  {Username: env.user.username, Principal: oidcauth.Principal{Subject: env.user.subject, AuthTime: now}},
		env.readOnlyLogin: {
			Username: env.admin.username, ReadOnly: true,
			Principal: oidcauth.Principal{Subject: env.admin.subject, Groups: []string{testAdminGroup}, ReadOnly: true},
		},
	}

	env.handler = New(Deps{
		Store: st, AccessTokens: accessTokens, Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(),
		APITokens: kittokens.NewAPITokens(services.API, st), MCPTokens: kittokens.NewMCPTokens(services.MCP, st),
		Tokens: services, AdminGroup: testAdminGroup, TokenLimits: tokenhttp.Config{MaxLifetime: 24 * time.Hour, LoginMaxAge: 15 * time.Minute},
	})

	return env
}

// mustCreateTokenUser returns an OIDC user with perms, an access token and
// an API token of theirs.
func (e tokenEnv) mustCreateTokenUser(t *testing.T, perms domain.Permissions) tokenUser {
	t.Helper()

	subject := uuid.NewString()

	u, err := e.st.CreateOIDCUser(t.Context(), "tok-"+subject[:8], "https://issuer.test", subject)
	if err != nil {
		t.Fatalf("CreateOIDCUser: %v", err)
	}

	if _, err := e.st.UpdateUser(t.Context(), u.Username, perms); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	return tokenUser{
		username: u.Username, subject: subject, login: "access-token-of-" + u.Username,
		apiToken: e.mustIssueAPIToken(t, subject),
	}
}

func (e tokenEnv) mustIssueAPIToken(t *testing.T, owner string) string {
	t.Helper()

	_, secret, err := e.services.API.Issue(t.Context(), apitoken.Spec{Owner: owner, Name: "test", CreatedBy: owner})
	if err != nil {
		t.Fatalf("issue api token: %v", err)
	}

	return secret
}

// do sends a request authenticated by bearer, in the header, or as ?token= if
// inQuery is set.
func (e tokenEnv) do(t *testing.T, method, path, bearer string, inQuery bool, body string) *httptest.ResponseRecorder {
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

	env := newTokenEnv(t)

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		bearer     func(tokenEnv) string
		inQuery    bool
		wantStatus int
	}{
		{name: "lists maps", method: http.MethodGet, path: mapsPath, wantStatus: http.StatusOK},
		{
			name: "user token can't create maps without the permission", method: http.MethodPost, path: mapsPath, body: `{"name":"from-user-token"}`,
			bearer: func(e tokenEnv) string { return e.user.apiToken }, wantStatus: http.StatusForbidden,
		},
		{name: "lists maps with query token", method: http.MethodGet, path: mapsPath, inQuery: true, wantStatus: http.StatusOK},
		{name: "creates a map", method: http.MethodPost, path: mapsPath, body: `{"name":"from-api-token"}`, wantStatus: http.StatusCreated},
		{name: "admin route refused", method: http.MethodGet, path: usersPath, wantStatus: http.StatusForbidden},
		{
			name: "admin route works for the owner's login", method: http.MethodGet, path: usersPath,
			bearer: func(e tokenEnv) string { return e.admin.login }, wantStatus: http.StatusOK,
		},
		{name: "can't create api tokens", method: http.MethodPost, path: apiTokensPath, body: `{"name":"x"}`, wantStatus: http.StatusForbidden},
		{name: "can't list api tokens", method: http.MethodGet, path: apiTokensPath, wantStatus: http.StatusForbidden},
		{name: "can't list mcp tokens", method: http.MethodGet, path: mcpTokensPath, wantStatus: http.StatusForbidden},
		{name: "can't issue service account tokens", method: http.MethodPost, path: "/api/service-accounts/ci/tokens", body: `{"name":"x"}`, wantStatus: http.StatusForbidden},
		{name: "not accepted on mcp", method: http.MethodPost, path: mcpPath, body: `{}`, wantStatus: http.StatusUnauthorized},
		{
			name: "read-only login can't list tokens", method: http.MethodGet, path: apiTokensPath,
			bearer: func(e tokenEnv) string { return e.readOnlyLogin }, wantStatus: http.StatusForbidden,
		},
		{
			name: "old login can list tokens", method: http.MethodGet, path: apiTokensPath,
			bearer: func(e tokenEnv) string { return e.oldLogin }, wantStatus: http.StatusOK,
		},
		{
			name: "old login can't create tokens", method: http.MethodPost, path: apiTokensPath, body: `{"name":"x"}`,
			bearer: func(e tokenEnv) string { return e.oldLogin }, wantStatus: http.StatusForbidden,
		},
		{name: "pre-kit token refused", method: http.MethodGet, path: mapsPath, bearer: func(tokenEnv) string { return "tsapi_old" }, wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bearer := env.admin.apiToken
			if tt.bearer != nil {
				bearer = tt.bearer(env)
			}

			if w := env.do(t, tt.method, tt.path, bearer, tt.inQuery, tt.body); w.Code != tt.wantStatus {
				t.Errorf("%s %s = %d (%s), want %d", tt.method, tt.path, w.Code, strings.TrimSpace(w.Body.String()), tt.wantStatus)
			}
		})
	}
}

// createdTestToken is what tmd-kit's token routes answer a creation with.
type createdTestToken struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Owner  string   `json:"owner"`
	Hint   string   `json:"hint"`
	Token  string   `json:"token"`
	Scopes []string `json:"scopes"`
}

// mustCreateToken creates a token with a POST to path with login.
func (e tokenEnv) mustCreateToken(t *testing.T, path, login, body string) createdTestToken {
	t.Helper()

	w := e.do(t, http.MethodPost, path, login, false, body)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST %s = %d (%s), want 201", path, w.Code, w.Body.String())
	}

	var created createdTestToken
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created token: %v", err)
	}

	return created
}

// mustGetPermissions returns who /permissions/me says bearer is.
func (e tokenEnv) mustGetPermissions(t *testing.T, bearer string) handler.CurrentPermissions {
	t.Helper()

	w := e.do(t, http.MethodGet, "/permissions/me", bearer, false, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /permissions/me = %d (%s), want 200", w.Code, w.Body.String())
	}

	var perms handler.CurrentPermissions
	if err := json.Unmarshal(w.Body.Bytes(), &perms); err != nil {
		t.Fatalf("decode permissions: %v", err)
	}

	return perms
}

// TestAPITokenActsAsOwner checks that a token's permissions are its owner's.
func TestAPITokenActsAsOwner(t *testing.T) {
	t.Parallel()

	env := newTokenEnv(t)

	tests := []struct {
		name         string
		token        string
		wantUsername string
		wantAdmin    bool
	}{
		{name: "admin's own token", token: env.admin.apiToken, wantUsername: env.admin.username, wantAdmin: true},
		{name: "user's own token", token: env.user.apiToken, wantUsername: env.user.username},
		{name: "user's access token", token: env.user.login, wantUsername: env.user.username},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			perms := env.mustGetPermissions(t, tt.token)
			if perms.Username != tt.wantUsername || perms.IsAdmin != tt.wantAdmin {
				t.Errorf("got %q (admin %v), want %q (admin %v)", perms.Username, perms.IsAdmin, tt.wantUsername, tt.wantAdmin)
			}
		})
	}
}

// TestAPITokenSelfServiceLifecycle creates, lists and revokes a token through
// the routes a signed-in user has.
func TestAPITokenSelfServiceLifecycle(t *testing.T) {
	t.Parallel()

	env := newTokenEnv(t)
	created := env.mustCreateToken(t, apiTokensPath, env.user.login, `{"name":"ci"}`)

	if created.Owner != env.user.subject || !strings.HasPrefix(created.Token, "tmd_tiles_api_") {
		t.Fatalf("created token %+v, want one of %s", created, env.user.subject)
	}

	if w := env.do(t, http.MethodGet, mapsPath, created.Token, true, ""); w.Code != http.StatusOK {
		t.Fatalf("new token as ?token= on GET /maps = %d, want 200", w.Code)
	}

	w := env.do(t, http.MethodGet, apiTokensPath, env.user.login, false, "")
	if body := w.Body.String(); w.Code != http.StatusOK || !strings.Contains(body, created.ID) || strings.Contains(body, created.Token) {
		t.Errorf("GET %s = %d %s, want 200 listing the token without its secret", apiTokensPath, w.Code, body)
	}

	if w := env.do(t, http.MethodDelete, apiTokensPath+"/"+created.ID, env.admin.login, false, ""); w.Code != http.StatusNotFound {
		t.Errorf("revoking someone else's token = %d, want 404", w.Code)
	}

	if w := env.do(t, http.MethodDelete, apiTokensPath+"/"+created.ID, env.user.login, false, ""); w.Code != http.StatusNoContent {
		t.Fatalf("DELETE %s/{id} = %d (%s), want 204", apiTokensPath, w.Code, w.Body.String())
	}

	for _, inQuery := range []bool{false, true} {
		if w := env.do(t, http.MethodGet, mapsPath, created.Token, inQuery, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("revoked token (in query: %v) on GET /maps = %d, want 401", inQuery, w.Code)
		}
	}

	logged, err := env.st.ListAuditLogs(t.Context(), domain.AuditLogFilter{EntityType: domain.EntityAPIToken, EntityID: created.ID})
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}

	if len(logged) != 2 || logged[0].Actor != env.user.username {
		t.Errorf("audit log of the token = %+v, want its creation and revocation by %s", logged, env.user.username)
	}
}

// TestServiceAccountTokens checks that admins, and only they, issue tokens of
// a service account, which acts as an account of its own without rights.
func TestServiceAccountTokens(t *testing.T) {
	t.Parallel()

	env := newTokenEnv(t)
	name := "ci-" + uuid.NewString()[:8]
	path := "/api/service-accounts/" + name + "/tokens"

	if w := env.do(t, http.MethodPost, path, env.user.login, false, `{"name":"x"}`); w.Code != http.StatusForbidden {
		t.Errorf("a non-admin issuing a service account token = %d, want 403", w.Code)
	}

	created := env.mustCreateToken(t, path, env.admin.login, `{"name":"deploy"}`)
	if created.Owner != "service:"+name {
		t.Fatalf("owner = %q, want service:%s", created.Owner, name)
	}

	perms := env.mustGetPermissions(t, created.Token)
	if perms.Username != "service:"+name || perms.GrantsMapVisibility() || perms.CanCreate {
		t.Errorf("service account token acts as %+v, want service:%s without rights", perms, name)
	}

	if w := env.do(t, http.MethodPost, mapsPath, created.Token, false, `{"name":"x"}`); w.Code != http.StatusForbidden {
		t.Errorf("service account creating a map = %d, want 403", w.Code)
	}
}

// TestMCPTokenLifecycle issues an MCP token limited to a map and checks where
// it works.
func TestMCPTokenLifecycle(t *testing.T) {
	t.Parallel()

	env := newTokenEnv(t)

	m, err := env.st.CreateMap(t.Context(), domain.NewMap{Name: "mcp-" + uuid.NewString()[:8], CreatedBy: env.user.username})
	if err != nil {
		t.Fatalf("CreateMap: %v", err)
	}

	hidden, err := env.st.CreateMap(t.Context(), domain.NewMap{Name: "hidden-" + uuid.NewString()[:8], CreatedBy: env.admin.username})
	if err != nil {
		t.Fatalf("CreateMap: %v", err)
	}

	refused := []struct{ name, body string }{
		{"a map the owner doesn't see", `{"name":"x","scopes":["maps:read","map:` + hidden.UUID.String() + `"]}`},
		{"a map that is no UUID", `{"name":"x","scopes":["map:nope"]}`},
		{"an unknown scope", `{"name":"x","scopes":["maps:admin"]}`},
		{"no scope", `{"name":"x","scopes":[]}`},
	}

	for _, r := range refused {
		if w := env.do(t, http.MethodPost, mcpTokensPath, env.user.login, false, r.body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: POST %s = %d (%s), want 400", r.name, mcpTokensPath, w.Code, w.Body.String())
		}
	}

	scope := domain.MapScope(m.UUID)
	created := env.mustCreateToken(t, mcpTokensPath, env.user.login, `{"name":"agent","scopes":["maps:read","`+scope+`"]}`)

	if !strings.HasPrefix(created.Token, "tmd_tiles_mcp_") || len(created.Scopes) != 2 {
		t.Fatalf("created %+v, want an MCP token with both scopes", created)
	}

	if w := env.do(t, http.MethodGet, mapsPath, created.Token, false, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("mcp token on GET /maps = %d, want 401", w.Code)
	}

	if w := env.do(t, http.MethodPost, mcpPath, created.Token, true, `{}`); w.Code != http.StatusUnauthorized {
		t.Errorf("mcp token as ?token= on /mcp = %d, want 401", w.Code)
	}

	if w := env.do(t, http.MethodPost, mcpPath, created.Token, false, `{}`); w.Code == http.StatusUnauthorized {
		t.Errorf("mcp token on /mcp = 401, want it accepted")
	}

	w := env.do(t, http.MethodGet, mcpTokensPath+"/scopes", env.user.login, false, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"map:{id}"`) {
		t.Errorf("GET %s/scopes = %d %s, want the scopes", mcpTokensPath, w.Code, w.Body.String())
	}
}

// TestMCPTokenReachesCreatedMap checks that a map created through an MCP token
// limited to a list of maps joins that list, and that a token reaching every
// map, or one revoked meanwhile, is left as it is.
func TestMCPTokenReachesCreatedMap(t *testing.T) {
	t.Parallel()

	env := newTokenEnv(t)
	create := handler.MapCreateHandler(env.st, env.services.MCP)

	issue := func(scopes ...string) mcptoken.Token {
		t.Helper()

		tok, _, err := env.services.MCP.Issue(t.Context(), mcptoken.Spec{
			Owner: env.admin.subject, Name: "agent", CreatedBy: env.admin.subject, Scopes: scopes,
		})
		if err != nil {
			t.Fatalf("issue mcp token: %v", err)
		}

		return tok
	}

	createVia := func(tok mcptoken.Token) domain.MapRecord {
		t.Helper()

		body := `{"name":"mcp-made-` + uuid.NewString()[:8] + `"}`
		r := httptest.NewRequestWithContext(auth.ContextWithMCPToken(t.Context(), env.admin.username, tok),
			http.MethodPost, mapsPath, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		create(w, r)

		var m domain.MapRecord
		if w.Code != http.StatusCreated || json.Unmarshal(w.Body.Bytes(), &m) != nil {
			t.Fatalf("create map = %d %s, want 201", w.Code, w.Body.String())
		}

		return m
	}

	scopesOf := func(id string) []string {
		t.Helper()

		list, err := env.services.MCP.List(t.Context(), env.admin.subject)
		if err != nil {
			t.Fatalf("List: %v", err)
		}

		for _, tok := range list {
			if tok.ID == id {
				return tok.Scopes
			}
		}

		return nil
	}

	listed := issue(domain.ScopeMapsRead, domain.ScopeCreateMaps)
	m := createVia(listed)

	if got := scopesOf(listed.ID); !slices.Contains(got, domain.MapScope(m.UUID)) {
		t.Errorf("listed token's scopes = %v, want the created map's", got)
	}

	all := issue(domain.ScopeMapsRead, domain.ScopeCreateMaps, domain.ScopeAllMaps)
	createVia(all)

	if got := scopesOf(all.ID); len(got) != 3 {
		t.Errorf("maps:* token's scopes = %v, want them unchanged", got)
	}

	revoked := issue(domain.ScopeMapsRead, domain.ScopeCreateMaps)
	if err := env.services.MCP.Revoke(t.Context(), env.admin.subject, revoked.ID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	createVia(revoked)
}

// TestDeletedUserTokensStayRevoked checks that deleting an account revokes
// its tokens for good: tmd-kit's tokens name their owner by OIDC subject, and
// the next sign-in provisions the account afresh.
func TestDeletedUserTokensStayRevoked(t *testing.T) {
	t.Parallel()

	env := newTokenEnv(t)

	mcpToken, _, err := env.services.MCP.Issue(t.Context(), mcptoken.Spec{
		Owner: env.user.subject, Name: "agent", CreatedBy: env.user.subject, Scopes: []string{domain.ScopeMapsRead},
	})
	if err != nil {
		t.Fatalf("issue mcp token: %v", err)
	}

	if err := env.st.DeleteUser(t.Context(), env.user.username); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	if w := env.do(t, http.MethodGet, mapsPath, env.user.apiToken, false, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("token of a deleted user = %d, want 401", w.Code)
	}

	if _, err := env.st.CreateOIDCUser(t.Context(), env.user.username, "https://issuer.test", env.user.subject); err != nil {
		t.Fatalf("CreateOIDCUser: %v", err)
	}

	if w := env.do(t, http.MethodGet, mapsPath, env.user.apiToken, false, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("token of a deleted and re-provisioned user = %d, want 401", w.Code)
	}

	list, err := env.services.MCP.List(t.Context(), env.user.subject)
	if err != nil || len(list) != 0 {
		t.Errorf("mcp tokens of the re-provisioned user = %v, %v; want none (had %s)", list, err, mcpToken.ID)
	}
}
