package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// FindUserByOIDCSubject returns the account linked to subject, or
// ErrUserNotFound. The issuer isn't part of the key: all trusted issuers are
// assumed to share one subject namespace.
func (s *Store) FindUserByOIDCSubject(ctx context.Context, subject string) (string, error) {
	var username string

	err := s.db.QueryRow(ctx, `SELECT username FROM users WHERE oidc_subject = $1`, subject).Scan(&username)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrUserNotFound
	}

	if err != nil {
		return "", fmt.Errorf("find user by oidc identity: %w", err)
	}

	return username, nil
}

// FindEnabledUserByOIDCSubject is FindUserByOIDCSubject without the accounts
// disabled in the directory.
func (s *Store) FindEnabledUserByOIDCSubject(ctx context.Context, subject string) (string, error) {
	username, err := queryColumn[string](ctx, s.db, `SELECT username FROM users WHERE oidc_subject = $1 AND disabled_at IS NULL`, subject)
	if err != nil {
		return "", fmt.Errorf("find enabled user by oidc identity: %w", err)
	}

	if len(username) == 0 {
		return "", domain.ErrUserNotFound
	}

	return username[0], nil
}

// CreateOIDCUser provisions an account for a first login as subject, with no
// permissions. If preferredUsername is taken, a random suffix is appended
// once. If a concurrent first login linked the subject first, that account is
// returned.
func (s *Store) CreateOIDCUser(ctx context.Context, preferredUsername, issuer, subject string) (domain.UserRecord, error) {
	u, err := s.insertOIDCUser(ctx, preferredUsername, issuer, subject)
	if err == nil {
		return u, nil
	}

	if isOIDCSubjectConflict(err) {
		return s.userByOIDCSubject(ctx, subject)
	}

	if !isPgErrCode(err, "23505") {
		return domain.UserRecord{}, fmt.Errorf("create oidc user: %w", err)
	}

	suffix, err := randomUsernameSuffix()
	if err != nil {
		return domain.UserRecord{}, err
	}

	u, err = s.insertOIDCUser(ctx, preferredUsername+"-"+suffix, issuer, subject)
	if isOIDCSubjectConflict(err) {
		return s.userByOIDCSubject(ctx, subject)
	}

	if err != nil {
		return domain.UserRecord{}, fmt.Errorf("create oidc user: %w", err)
	}

	return u, nil
}

// oidcSubjectIndex is the baseline migration's unique index on
// users.oidc_subject; its name tells a subject conflict from a username
// conflict.
const oidcSubjectIndex = "idx_users_oidc_subject_unique"

func isOIDCSubjectConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == oidcSubjectIndex
}

func (s *Store) userByOIDCSubject(ctx context.Context, subject string) (domain.UserRecord, error) {
	u, err := queryOne[domain.UserRecord](ctx, s.db, `SELECT `+userColumns+` FROM users WHERE oidc_subject = $1`, subject)
	if err != nil {
		return domain.UserRecord{}, fmt.Errorf("create oidc user: load existing account: %w", err)
	}

	return u, nil
}

// insertOIDCUser records the provisioning in the audit log once the account
// exists.
func (s *Store) insertOIDCUser(ctx context.Context, username, issuer, subject string) (domain.UserRecord, error) {
	u, err := insertUser(ctx, s.db, domain.UserRecord{Username: username, OIDCIssuer: issuer, OIDCSubject: subject})
	if err != nil {
		return domain.UserRecord{}, err
	}

	slog.InfoContext(ctx, "provisioned oidc account", "user", u.Username, "oidc_issuer", issuer)
	s.recordAccountChange(ctx, oidcSyncActor, "provision", u.Username, fmt.Sprintf("issuer=%q", issuer))

	return u, nil
}

func randomUsernameSuffix() (string, error) {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate username suffix: %w", err)
	}

	return hex.EncodeToString(buf), nil
}
