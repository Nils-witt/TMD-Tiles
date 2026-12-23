// Package oidc accepts the identity provider's access tokens as bearer
// tokens, provisioning a local account for each new subject. Its back-channel
// logouts arrive at handler.BackchannelLogoutHandler. The web UI signs in at
// the provider itself (authorization code flow with PKCE) and sends the access
// tokens it gets.
package oidc

import (
	"context"
	"errors"
	"log/slog"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// oidcClaims is the subset of the token's profile claims used to resolve or
// provision a local account.
type oidcClaims struct {
	PreferredUsername string
	Email             string
	// Groups is matched against groups.oidc_group_claim at each sync.
	Groups []string
}

// Accounts resolves access tokens' subjects to the tile server's accounts
// and provisions new ones; postgres.Store implements it.
type Accounts interface {
	FindUserByOIDCSubject(ctx context.Context, subject string) (string, error)
	CreateOIDCUser(ctx context.Context, preferredUsername, issuer, subject string) (domain.UserRecord, error)
	SyncGroupMembershipByOIDCClaims(ctx context.Context, username string, claimValues []string) error
}

// ReadOnlyAccounts are the accounts of a read-only cache: the cloud's, which it
// neither adds to nor changes.
type ReadOnlyAccounts struct {
	Accounts
}

// CreateOIDCUser returns domain.ErrUserNotFound: who never used the cloud's
// tile server has no account here.
func (ReadOnlyAccounts) CreateOIDCUser(context.Context, string, string, string) (domain.UserRecord, error) {
	return domain.UserRecord{}, domain.ErrUserNotFound
}

// SyncGroupMembershipByOIDCClaims leaves the groups as the cloud has them.
func (ReadOnlyAccounts) SyncGroupMembershipByOIDCClaims(context.Context, string, []string) error {
	return nil
}

// resolveOIDCUsername matches the subject regardless of issuer (see
// postgres.FindUserByOIDCSubject) and provisions an account for a new one.
// Groups are only synced if syncGroups is set, since a token may not carry
// them.
func resolveOIDCUsername(ctx context.Context, st Accounts, issuer, subject string, claims oidcClaims, syncGroups bool) (string, error) {
	username, err := st.FindUserByOIDCSubject(ctx, subject)
	if err == nil {
		if syncGroups {
			syncOIDCGroups(ctx, st, username, claims)
		}

		return username, nil
	}

	if !errors.Is(err, domain.ErrUserNotFound) {
		return "", err
	}

	candidate := firstNonEmpty(claims.PreferredUsername, claims.Email, subject)

	u, err := st.CreateOIDCUser(ctx, candidate, issuer, subject)
	if err != nil {
		return "", err
	}

	if syncGroups {
		syncOIDCGroups(ctx, st, u.Username, claims)
	}

	return u.Username, nil
}

// syncOIDCGroups only logs a failure, so an IdP group that can't be linked
// doesn't lock its members out.
func syncOIDCGroups(ctx context.Context, st Accounts, username string, claims oidcClaims) {
	if err := st.SyncGroupMembershipByOIDCClaims(ctx, username, claims.Groups); err != nil {
		slog.ErrorContext(ctx, "failed to sync oidc group membership", "user", username, "error", err)
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}
