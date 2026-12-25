package auth

import (
	"context"

	"github.com/google/uuid"
	kitauth "nilswitt.dev/tmd-kit/auth"
	"nilswitt.dev/tmd-kit/tokens"
	"nilswitt.dev/tmd-kit/tokens/mcptoken"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/requestlog"
	"nilswitt.dev/tmd-tiles/internal/usecase"
)

type contextKey string

const (
	usernameContextKey contextKey = "username"
	apiKeyIDContextKey contextKey = "apiKeyID"
)

// UsernameFromContext returns the username stored in ctx by
// ContextWithUsername, or "" if none is present.
func UsernameFromContext(ctx context.Context) string {
	username, _ := ctx.Value(usernameContextKey).(string)
	return username
}

// APIKeyIDFromContext returns the API key ID stored in ctx by
// ContextWithAPIKeyID.
func APIKeyIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(apiKeyIDContextKey).(uuid.UUID)
	return id, ok
}

// ContextWithUsername returns a copy of ctx carrying username, retrievable
// via UsernameFromContext. It also hands username to the request log, since
// every authentication path goes through here.
func ContextWithUsername(ctx context.Context, username string) context.Context {
	requestlog.SetUser(ctx, username)

	return context.WithValue(ctx, usernameContextKey, username)
}

// ContextWithAPIKeyID returns a copy of ctx carrying id, retrievable via
// APIKeyIDFromContext.
func ContextWithAPIKeyID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, apiKeyIDContextKey, id)
}

// ContextWithAccessToken returns a copy of ctx authenticated by the access
// token t: its username, and its tmd-kit principal for the token routes.
func ContextWithAccessToken(ctx context.Context, t usecase.AccessToken) context.Context {
	p := t.Principal

	return kitauth.WithPrincipal(ContextWithUsername(ctx, t.Username), kitauth.Principal{
		Method: kitauth.MethodOIDC, Subject: p.Subject, OwnerKind: tokens.OwnerUser,
		ReadOnly: t.ReadOnly, OIDC: &p, ExpiresAt: p.ExpiresAt,
	})
}

// ContextWithAPIToken returns a copy of ctx authenticated by the static API
// token t of the user username.
func ContextWithAPIToken(ctx context.Context, username string, t tokens.Token) context.Context {
	return kitauth.WithPrincipal(ContextWithUsername(ctx, username), tokenPrincipal(kitauth.MethodAPIToken, t, nil))
}

// ContextWithMCPToken returns a copy of ctx authenticated by the MCP token t
// of the user username, retrievable via MCPTokenFromContext.
func ContextWithMCPToken(ctx context.Context, username string, t mcptoken.Token) context.Context {
	return kitauth.WithPrincipal(ContextWithUsername(ctx, username), tokenPrincipal(kitauth.MethodMCPToken, t.Token, t.Scopes))
}

func tokenPrincipal(method kitauth.Method, t tokens.Token, scopes []string) kitauth.Principal {
	p := kitauth.Principal{
		Method: method, Subject: t.Owner, OwnerKind: t.OwnerKind, TokenID: t.ID, Scopes: scopes,
	}
	if t.ExpiresAt != nil {
		p.ExpiresAt = *t.ExpiresAt
	}

	return p
}

// MCPToken is the MCP token a request on /mcp authenticated with.
type MCPToken struct {
	ID       string
	Username string
	// Scopes are those of its grants its owner holds now (see
	// domain.MCPGrantsOf).
	Scopes []string
}

// MCPTokenFromContext returns the MCP token stored in ctx by
// ContextWithMCPToken: present only on a request MCPTokenMiddleware
// authenticated.
func MCPTokenFromContext(ctx context.Context) (MCPToken, bool) {
	p, ok := kitauth.FromContext(ctx)
	if !ok || p.Method != kitauth.MethodMCPToken {
		return MCPToken{}, false
	}

	return MCPToken{ID: p.TokenID, Username: UsernameFromContext(ctx), Scopes: p.Scopes}, true
}

// APITokenIDFromContext returns the id of the static API token stored in ctx
// by ContextWithAPIToken: present only on a request authenticated by one.
func APITokenIDFromContext(ctx context.Context) (string, bool) {
	p, ok := kitauth.FromContext(ctx)
	if !ok || p.Method != kitauth.MethodAPIToken {
		return "", false
	}

	return p.TokenID, true
}

// IsReadOnly reports whether ctx was authenticated by a read-only issuer's
// access token.
func IsReadOnly(ctx context.Context) bool {
	p, ok := kitauth.FromContext(ctx)
	return ok && p.ReadOnly
}

// IsDelegatedCredential reports whether ctx was authenticated by a credential
// that acts for a user without being their interactive session: an API key,
// an API token, a read-only issuer's access token or a screen's token. Such a credential may not
// use admin routes, so a leaked one can't take over the server; tmd-kit's
// token routes refuse it too (auth.Principal.IsOIDC), so it can't mint more.
func IsDelegatedCredential(ctx context.Context) bool {
	_, isAPIKey := APIKeyIDFromContext(ctx)
	_, isAPIToken := APITokenIDFromContext(ctx)
	_, isScreen := ScreenGrantFromContext(ctx)

	return isAPIKey || isAPIToken || isScreen || IsReadOnly(ctx)
}
