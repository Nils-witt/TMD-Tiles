// Package usecase is the tile server's application layer. The use cases live
// in its sub-packages (access, events, mapdata), which depend on domain only;
// this package holds what the adapters and the HTTP delivery exchange beyond
// the entities.
package usecase

import "nilswitt.dev/tmd-kit/oidcauth"

// AccessToken is who a verified access token authenticates.
type AccessToken struct {
	Username string
	// ReadOnly is set for the tokens of a read-only issuer: they may only
	// make GET and HEAD requests.
	ReadOnly bool
	// Principal is what the provider says of the token's subject, for
	// tmd-kit's token routes (the admin group, among others).
	Principal oidcauth.Principal
}
