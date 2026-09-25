package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
)

// FindUserByOIDCSubject returns the username of the local account linked to
// the given OIDC subject (see CreateOIDCUser), or ErrUserNotFound if no
// account is linked yet. The issuer is deliberately not part of the key:
// every trusted issuer (the login provider and any additional access-token
// issuers) is assumed to share one subject namespace, so the same subject
// arriving via different issuers is the same account. If more than one
// account is linked to subject — possible for accounts provisioned before
// accounts were keyed this way, or by two concurrent first logins via
// different issuers — the oldest one wins, consistently.
func (s *Store) FindUserByOIDCSubject(ctx context.Context, subject string) (string, error) {
	var username string

	err := s.db.WithContext(ctx).Raw(`SELECT username FROM users WHERE oidc_subject = ? ORDER BY created_at, id LIMIT 1`, subject).Row().Scan(&username)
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

	if !isPgErrCode(err, "23505") {
		return UserRecord{}, fmt.Errorf("create oidc user: %w", err)
	}

	suffix, err := randomUsernameSuffix()
	if err != nil {
		return UserRecord{}, err
	}

	u, err = s.insertOIDCUser(ctx, preferredUsername+"-"+suffix, issuer, subject, hash)
	if err != nil {
		return UserRecord{}, fmt.Errorf("create oidc user: %w", err)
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
