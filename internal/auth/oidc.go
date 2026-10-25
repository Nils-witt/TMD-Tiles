package auth

import (
	"context"
	"errors"

	"nilswitt.dev/tileserve-go/internal/auth/oidc"
)

// ApplicationOIDCConfig configures the OpenID Connect login, the only way to
// sign in interactively.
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

// errOIDCLoginRequired reports a config missing any of the login fields.
var errOIDCLoginRequired = errors.New("oidc-issuer-url, oidc-client-id, oidc-client-secret and oidc-redirect-url must all be set: OpenID Connect is the only way to sign in")

// Validate reports whether config enables OIDC login, without contacting the
// provider.
func (config ApplicationOIDCConfig) Validate() error {
	if config.IssuerURL == "" || config.ClientID == "" || config.ClientSecret == "" || config.RedirectURL == "" {
		return errOIDCLoginRequired
	}

	return nil
}

// NewOIDCAuthenticator builds the OIDC login authenticator from config,
// rejecting a config that fails Validate.
func NewOIDCAuthenticator(ctx context.Context, config ApplicationOIDCConfig) (*oidc.Authenticator, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return oidc.NewAuthenticator(ctx, config.IssuerURL, config.ClientID, config.ClientSecret, config.RedirectURL)
}
