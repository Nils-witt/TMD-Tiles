package http

import (
	"context"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	"nilswitt.dev/tmd-kit/tokens"
	"nilswitt.dev/tmd-kit/tokens/tokenhttp"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
)

// registerTokenRoutes serves tmd-kit's token routes: the caller's own API and
// MCP tokens, and, for members of the admin group, the API tokens of service
// accounts. They require a full sign-in with the OpenID provider
// (auth.Principal.IsOIDC), so no token, API key or read-only access token can
// mint more.
func (r *routes) registerTokenRoutes() {
	if r.Tokens.API == nil {
		return
	}

	tokenhttp.Register(r.authed.Group("", r.recordTokenChanges), tokenhttp.Options{
		Config:         r.TokenLimits,
		APITokens:      r.Tokens.API,
		MCPTokens:      r.Tokens.MCP,
		AdminGroup:     r.AdminGroup,
		ServiceAccount: r.ensureServiceAccount,
	})
}

// ensureServiceAccount gives the service account name an account of the tile
// server on an admin's first use of it, without permissions: its API tokens
// act as that account, which admins grant rights like any other.
func (r *routes) ensureServiceAccount(ctx context.Context, name string) error {
	owner, err := tokens.ServiceOwner(name)
	if err != nil {
		return err
	}

	_, err = r.Store.EnsureServiceAccount(ctx, owner, auth.UsernameFromContext(ctx))

	return err
}

// recordTokenChanges records a token created or revoked through tmd-kit's
// routes in the audit log, which also tells the owner's open UIs (/ws) to
// reload their tokens.
func (r *routes) recordTokenChanges(c *gin.Context) {
	c.Next()

	var action, id string

	switch status := c.Writer.Status(); {
	case c.Request.Method == http.MethodPost && status == http.StatusCreated:
		action, id = "create", path.Base(c.Writer.Header().Get("Location"))
	case c.Request.Method == http.MethodDelete && status == http.StatusNoContent:
		action, id = "revoke", c.Param("id")
	default:
		return
	}

	owner := auth.UsernameFromContext(c.Request.Context())
	if name := c.Param("name"); name != "" {
		owner, _ = tokens.ServiceOwner(name)
	}

	change := auditlog.APIToken(action, id, owner, "")
	if strings.HasPrefix(c.FullPath(), tokenhttp.MCPTokensPath) {
		change = auditlog.MCPToken(action, id, owner, "")
	}

	auditlog.Record(c.Request, r.Store, change)
}
