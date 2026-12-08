// Package oidc accepts the identity provider's access tokens as bearer
// tokens, provisioning a local account for each new subject, and receives
// its back-channel logouts. The web UI signs in at the provider itself
// (authorization code flow with PKCE) and sends the access tokens it gets.
package oidc

import (
	"context"
	"errors"
	"log/slog"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// oidcClaims is the subset of the token's profile claims used to resolve or
// provision a local account.
type oidcClaims struct {
	PreferredUsername string
	Email             string
	// Groups is matched against groups.oidc_group_claim at each sync.
	Groups []string
}

// resolveOIDCUsername matches the subject regardless of issuer (see
// postgres.FindUserByOIDCSubject) and provisions an account for a new one.
// Groups are only synced if syncGroups is set, since a token may not carry
// them.
func resolveOIDCUsername(ctx context.Context, st *postgres.Store, issuer, subject string, claims oidcClaims, syncGroups bool) (string, error) {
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
func syncOIDCGroups(ctx context.Context, st *postgres.Store, username string, claims oidcClaims) {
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
