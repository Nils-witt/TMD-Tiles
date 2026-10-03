package auth

import (
	"context"
	"errors"

	"nilswitt.dev/tileserve-go/internal/auth/oidc"
)

// ApplicationOIDCConfig is tileserve-go's own configuration for an optional
// OpenID Connect login, translated into oidc.NewAuthenticator's arguments by
// NewOIDCAuthenticator.
type ApplicationOIDCConfig struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string

	// AccessTokenAudiences, if non-empty, lets API clients present a JWT
	// access token directly as their bearer token, provided its aud claim
	// contains at least one of these values. Tokens are accepted from the
	// login provider above (if configured) and from AccessTokenIssuers (see
	// oidc.NewAccessTokenAuthenticator).
	AccessTokenAudiences []string

	// AccessTokenIssuers are additional issuers whose access tokens are
	// trusted alongside the login provider's. They don't need login to be
	// configured at all.
	AccessTokenIssuers []string

	// AdminGroup, if set, is a "groups" claim value whose members are admins:
	// the linked group is given admin on startup (see
	// store.EnsureOIDCAdminGroup), and login re-syncs who is in it.
	AdminGroup string
}

// NewOIDCAuthenticator builds an OIDC authenticator from config, or returns
// a nil authenticator (and nil error) if config is entirely empty, meaning
// OIDC login isn't configured. A config with only some fields set is
// rejected, since a partial configuration can never work.
func NewOIDCAuthenticator(ctx context.Context, config ApplicationOIDCConfig) (*oidc.Authenticator, error) {
	if config.IssuerURL == "" && config.ClientID == "" && config.ClientSecret == "" && config.RedirectURL == "" {
		return nil, nil
	}

	if config.IssuerURL == "" || config.ClientID == "" || config.ClientSecret == "" || config.RedirectURL == "" {
		return nil, errors.New("oidc-issuer-url, oidc-client-id, oidc-client-secret, and oidc-redirect-url must all be set together to enable OpenID Connect login")
	}

	return oidc.NewAuthenticator(ctx, config.IssuerURL, config.ClientID, config.ClientSecret, config.RedirectURL)
}
