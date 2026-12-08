package auth

import (
	"context"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/requestlog"
	"nilswitt.dev/tmd-tiles/internal/store"
)

type contextKey string

const (
	usernameContextKey contextKey = "username"
	apiKeyIDContextKey contextKey = "apiKeyID"
	mcpTokenContextKey contextKey = "mcpToken"
	apiTokenContextKey contextKey = "apiTokenID"
	readOnlyContextKey contextKey = "readOnly"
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

// MCPTokenFromContext returns the MCP token stored in ctx by
// ContextWithMCPToken: present only on a request MCPTokenMiddleware
// authenticated.
func MCPTokenFromContext(ctx context.Context) (store.ResolvedMCPToken, bool) {
	token, ok := ctx.Value(mcpTokenContextKey).(store.ResolvedMCPToken)
	return token, ok
}

// ContextWithMCPToken returns a copy of ctx carrying token, retrievable via
// MCPTokenFromContext, and token's owner, retrievable via
// UsernameFromContext.
func ContextWithMCPToken(ctx context.Context, token store.ResolvedMCPToken) context.Context {
	return context.WithValue(ContextWithUsername(ctx, token.Username), mcpTokenContextKey, token)
}

// APITokenIDFromContext returns the id of the API token stored in ctx by
// ContextWithAPIToken: present only on a request authenticated by one.
func APITokenIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(apiTokenContextKey).(uuid.UUID)
	return id, ok
}

// ContextWithAPIToken returns a copy of ctx carrying token's id, retrievable
// via APITokenIDFromContext, and token's owner, retrievable via
// UsernameFromContext.
func ContextWithAPIToken(ctx context.Context, token store.ResolvedAPIToken) context.Context {
	return context.WithValue(ContextWithUsername(ctx, token.Username), apiTokenContextKey, token.ID)
}

// IsReadOnly reports whether ctx was authenticated by a read-only issuer's
// access token.
func IsReadOnly(ctx context.Context) bool {
	readOnly, _ := ctx.Value(readOnlyContextKey).(bool)
	return readOnly
}

// IsDelegatedCredential reports whether ctx was authenticated by a credential
// that acts for a user without being their interactive session: an API key,
// an API token or a read-only issuer's access token. Such a credential may
// not manage credentials or use admin routes, so a leaked one can't mint
// more or take over the server.
func IsDelegatedCredential(ctx context.Context) bool {
	_, isAPIKey := APIKeyIDFromContext(ctx)
	_, isAPIToken := APITokenIDFromContext(ctx)

	return isAPIKey || isAPIToken || IsReadOnly(ctx)
}
