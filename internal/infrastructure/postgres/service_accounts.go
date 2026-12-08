package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// EnsureServiceAccount returns the account of the tmd-kit service account
// owner ("service:<client>"), creating it without permissions on first use,
// recorded as actor's doing. Its username and OIDC subject are both owner: a
// provider never issues such a subject, so no sign-in can reach the account,
// and admins grant it rights like any other.
func (s *Store) EnsureServiceAccount(ctx context.Context, owner, actor string) (domain.UserRecord, error) {
	u, err := s.serviceAccount(ctx, owner)
	if !errors.Is(err, domain.ErrUserNotFound) {
		return u, err
	}

	u, err = insertUser(ctx, s.db, domain.UserRecord{Username: owner, OIDCSubject: owner})
	if isOIDCSubjectConflict(err) {
		return s.serviceAccount(ctx, owner)
	}

	if err != nil {
		return domain.UserRecord{}, fmt.Errorf("create service account %s: %w", owner, err)
	}

	s.recordAccountChange(ctx, actor, "provision", u.Username, "service account")

	return u, nil
}

func (s *Store) serviceAccount(ctx context.Context, owner string) (domain.UserRecord, error) {
	u, err := queryOne[domain.UserRecord](ctx, s.db, `SELECT `+userColumns+` FROM users WHERE oidc_subject = $1`, owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.UserRecord{}, domain.ErrUserNotFound
	}

	if err != nil {
		return domain.UserRecord{}, fmt.Errorf("get service account %s: %w", owner, err)
	}

	return u, nil
}
