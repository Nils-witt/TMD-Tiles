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

// FindUserByOIDCSubject returns the username of the local account linked to
// the given OIDC subject (see CreateOIDCUser), or ErrUserNotFound if no
// account is linked yet. The issuer is deliberately not part of the key:
// every trusted issuer (the login provider and any additional access-token
// issuers) is assumed to share one subject namespace, so the same subject
// arriving via different issuers is the same account. A subject is linked
// to at most one account (see oidcSubjectIndex).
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

// CreateOIDCUser auto-provisions a local account for a first-time login as
// the given OIDC subject, linking it so a later login as that subject — via
// any trusted issuer — resolves back to it via FindUserByOIDCSubject. issuer
// is recorded as the one the account was first seen from. It starts with no
// permissions at all (can_create/edit/delete and is_admin all false) — least
// privilege for an identity nobody has vetted; an admin grants whatever
// access is appropriate afterward via the existing /users API. Its
// password_hash is set to a random value never handed back to anyone, so the
// account has no usable password of its own; it can only ever sign in via
// OIDC.
//
// preferredUsername is tried as-is first; if it's already taken by some
// other account, a short random suffix is appended and creation is retried
// once so provisioning doesn't fail just because the name collides.
//
// If subject turns out to be linked to an account already — a concurrent
// first login as the same subject (possibly via another issuer) won the
// race — that account is returned instead of creating a second one.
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

// isOIDCSubjectConflict reports whether err is a unique violation of
// oidcSubjectIndex, i.e. the subject is already linked to an account.
func isOIDCSubjectConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == oidcSubjectIndex
}

// userByOIDCSubject returns the account linked to subject.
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

// randomUsernameSuffix returns a short random hex string used to disambiguate
// an auto-provisioned OIDC username that collides with an existing account.
func randomUsernameSuffix() (string, error) {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate username suffix: %w", err)
	}

	return hex.EncodeToString(buf), nil
}
