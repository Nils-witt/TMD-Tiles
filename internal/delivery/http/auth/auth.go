// Package auth provides the bearer-token middleware and the context helpers
// that carry the authenticated identity downstream.
//
// A request is authenticated by one of:
//   - a static API token of tmd-kit ("tmd_tiles_api_…"), acting for its
//     owner (StaticTokens);
//   - an OpenID Connect access token of the login provider, a trusted issuer
//     or a read-only issuer (AccessTokenAuthenticator);
//   - an API-key JWT (RS256, jwt.ParseBearerToken), sent by API clients and
//     other tile servers.
//
// Without a token, a trusted proxy may name the client certificate it
// verified (ProxyAuth), with all the rights of the account it names.
//
// MCP tokens ("tmd_tiles_mcp_…") authenticate only the /mcp route
// (MCPTokenMiddleware). Next to the username, every request authenticated by
// an access token or a static token carries a tmd-kit auth.Principal, which
// tmd-kit's token routes check.
package auth
