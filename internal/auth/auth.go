// Package auth provides the bearer-token middleware and the context helpers
// that carry the authenticated identity downstream.
//
// A request is authenticated by one of:
//   - an API token (store.APITokenPrefix), acting for its owner;
//   - an OpenID Connect access token of the login provider, a trusted issuer
//     or a read-only issuer (AccessTokenAuthenticator);
//   - an API-key JWT (RS256, jwt.ParseBearerToken), sent by API clients and
//     other tile servers.
//
// MCP tokens authenticate only the /mcp route (MCPTokenMiddleware).
package auth
