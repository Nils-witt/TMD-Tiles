// Package screens authenticates the screens of Universam, browsers that show
// a dashboard without a user signed in, by the tokens its API signs for them
// (tmd-kit screentoken).
package screens

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/screentoken"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// Accounts finds the account of the user who sent a screen its map.
type Accounts interface {
	// FindEnabledUserByOIDCSubject returns domain.ErrUserNotFound for a
	// subject without an account, or with a disabled one.
	FindEnabledUserByOIDCSubject(ctx context.Context, subject string) (string, error)
}

// Authenticator resolves screen tokens. A nil *Authenticator handles none.
type Authenticator struct {
	verifier *screentoken.Verifier
	accounts Accounts
}

// New returns the Authenticator for the screens of the API at apiURL, which
// serves the key their tokens are signed with.
func New(apiURL string, accounts Accounts) (*Authenticator, error) {
	verifier, err := screentoken.NewVerifier(screentoken.Options{KeyURL: strings.TrimRight(apiURL, "/") + screentoken.KeyPath})
	if err != nil {
		return nil, fmt.Errorf("screen tokens: %w", err)
	}

	return &Authenticator{verifier: verifier, accounts: accounts}, nil
}

// IsScreenToken picks the tokens by their unverified iss claim. It only
// chooses the verification path.
func (a *Authenticator) IsScreenToken(raw string) bool {
	if a == nil {
		return false
	}

	claims := jwt.RegisteredClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(raw, &claims); err != nil {
		return false
	}

	return claims.Issuer == screentoken.TokenIssuer
}

// AuthenticateScreenToken returns the account the screen reads as, that of
// the user who sent it its map, and the maps it may read of those the account
// sees. The account is never created: whoever sent a map has been here. The
// errors of a token that is not accepted wrap domain.ErrScreenTokenRejected.
func (a *Authenticator) AuthenticateScreenToken(ctx context.Context, raw string) (string, domain.ScreenGrant, error) {
	grant, err := a.verifier.Verify(ctx, raw)
	if errors.Is(err, screentoken.ErrInvalid) {
		return "", domain.ScreenGrant{}, fmt.Errorf("%w: %w", domain.ErrScreenTokenRejected, err)
	}

	if err != nil {
		return "", domain.ScreenGrant{}, fmt.Errorf("verify screen token: %w", err)
	}

	maps := make([]uuid.UUID, 0, len(grant.Maps))

	for _, raw := range grant.Maps {
		id, err := uuid.Parse(raw)
		if err != nil {
			return "", domain.ScreenGrant{}, fmt.Errorf("%w: map %q is no uuid", domain.ErrScreenTokenRejected, raw)
		}

		maps = append(maps, id)
	}

	username, err := a.accounts.FindEnabledUserByOIDCSubject(ctx, grant.User)
	if errors.Is(err, domain.ErrUserNotFound) {
		return "", domain.ScreenGrant{}, fmt.Errorf("%w: the sender of the map has no enabled account", domain.ErrScreenTokenRejected)
	}

	if err != nil {
		return "", domain.ScreenGrant{}, fmt.Errorf("resolve the sender of the map: %w", err)
	}

	return username, domain.ScreenGrant{Maps: maps}, nil
}
