package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// FindUserByOIDCSubject returns the account linked to subject, or
// ErrUserNotFound. The issuer isn't part of the key: all trusted issuers are
// assumed to share one subject namespace.
func (s *Store) FindUserByOIDCSubject(ctx context.Context, subject string) (string, error) {
	var username string

	err := s.db.WithContext(ctx).Raw(`SELECT username FROM users WHERE oidc_subject = ?`, subject).Row().Scan(&username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUserNotFound
	}

	if err != nil {
		return "", fmt.Errorf("find user by oidc identity: %w", err)
	}

	return username, nil
}

// CreateOIDCUser provisions an account for a first login as subject, with no
// permissions and a random, never disclosed password hash, so it can only sign
// in via OIDC. If preferredUsername is taken, a random suffix is appended once.
// If a concurrent first login linked the subject first, that account is
// returned.
func (s *Store) CreateOIDCUser(ctx context.Context, preferredUsername, issuer, subject string) (UserRecord, error) {
	randomPassword, err := newRefreshTokenValue()
	if err != nil {
		return UserRecord{}, err
	}

	hash, err := hashPassword(randomPassword)
	if err != nil {
		return UserRecord{}, err
	}

	u, err := s.insertOIDCUser(ctx, preferredUsername, issuer, subject, hash)
	if err == nil {
		return u, nil
	}

	if isOIDCSubjectConflict(err) {
		return s.userByOIDCSubject(ctx, subject)
	}

	if !isPgErrCode(err, "23505") {
		return UserRecord{}, fmt.Errorf("create oidc user: %w", err)
	}

	suffix, err := randomUsernameSuffix()
	if err != nil {
		return UserRecord{}, err
	}

	u, err = s.insertOIDCUser(ctx, preferredUsername+"-"+suffix, issuer, subject, hash)
	if isOIDCSubjectConflict(err) {
		return s.userByOIDCSubject(ctx, subject)
	}

	if err != nil {
		return UserRecord{}, fmt.Errorf("create oidc user: %w", err)
	}

	return u, nil
}

func isOIDCSubjectConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == oidcSubjectIndex
}

func (s *Store) userByOIDCSubject(ctx context.Context, subject string) (UserRecord, error) {
	var u UserRecord
	if err := s.db.WithContext(ctx).Where("oidc_subject = ?", subject).First(&u).Error; err != nil {
		return UserRecord{}, fmt.Errorf("create oidc user: load existing account: %w", err)
	}

	return u, nil
}

func (s *Store) insertOIDCUser(ctx context.Context, username, issuer, subject, passwordHash string) (UserRecord, error) {
	u := UserRecord{Username: username, PasswordHash: passwordHash, OIDCIssuer: issuer, OIDCSubject: subject}

	if err := s.db.WithContext(ctx).Create(&u).Error; err != nil {
		return UserRecord{}, err
	}

	return u, nil
}

func randomUsernameSuffix() (string, error) {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate username suffix: %w", err)
	}

	return hex.EncodeToString(buf), nil
}
