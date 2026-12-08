package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// APITokenPrefix lets the auth middleware tell an API token from a JWT without
// a lookup, and lets secret scanners recognize a leaked one.
const APITokenPrefix = "tsapi_"

var (
	// ErrInvalidAPIToken reports an unknown, revoked or expired API token.
	ErrInvalidAPIToken = errors.New("invalid, revoked or expired api token")
	// ErrAPITokenNotFound reports a missing API token.
	ErrAPITokenNotFound = errors.New("api token not found")
)

// APITokenRecord is a long-lived bearer token for the REST API that acts with
// its owner's permissions, which are looked up on every request. Only its
// SHA3-256 digest is stored.
type APITokenRecord struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Username  string    `json:"username" db:"username"`
	Name      string    `json:"name" db:"name"`
	TokenHash string    `json:"-" db:"token_hash"`
	// Hint (e.g. "tsapi_…a1B2") recognizes a token without allowing its use.
	Hint      string     `json:"hint" db:"hint"`
	CreatedAt time.Time  `json:"createdAt" db:"created_at"`
	CreatedBy string     `json:"createdBy" db:"created_by"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty" db:"expires_at"`
	RevokedAt *time.Time `json:"-" db:"revoked_at"`
}

//nolint:gosec // G101: column names, not a credential
const apiTokenColumns = "id, username, name, token_hash, hint, created_at, created_by, expires_at, revoked_at"

// APITokenSpec describes a token to issue. A nil ExpiresAt means until revoked.
type APITokenSpec struct {
	Name      string
	ExpiresAt *time.Time
	// CreatedBy is who issued the token: its owner, or an admin acting for
	// them.
	CreatedBy string
}

// activeAPITokens is the WHERE condition matching tokens that still
// authenticate: neither revoked nor expired.
//
//nolint:gosec // G101: a SQL condition, not a credential
const activeAPITokens = "revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())"

// CreateAPIToken issues a token to username and returns the stored record and
// the token, which can't be retrieved again. It returns ErrUserNotFound for an
// unknown user.
func (s *Store) CreateAPIToken(ctx context.Context, username string, spec APITokenSpec) (APITokenRecord, string, error) {
	token, err := newOpaqueToken(APITokenPrefix)
	if err != nil {
		return APITokenRecord{}, "", err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return APITokenRecord{}, "", fmt.Errorf("generate api token id: %w", err)
	}

	rec := APITokenRecord{
		ID:        id,
		Username:  username,
		Name:      spec.Name,
		TokenHash: hashOpaqueToken(token),
		Hint:      opaqueTokenHint(APITokenPrefix, token),
		CreatedBy: spec.CreatedBy,
		ExpiresAt: spec.ExpiresAt,
	}

	err = s.db.QueryRow(ctx, `
		INSERT INTO api_tokens (id, username, name, token_hash, hint, created_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING created_at
	`, rec.ID, rec.Username, rec.Name, rec.TokenHash, rec.Hint, rec.CreatedBy, rec.ExpiresAt).Scan(&rec.CreatedAt)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return APITokenRecord{}, "", ErrUserNotFound
		}

		return APITokenRecord{}, "", fmt.Errorf("create api token: %w", err)
	}

	return rec, token, nil
}

// ListAPITokens returns username's active API tokens, newest first.
func (s *Store) ListAPITokens(ctx context.Context, username string) ([]APITokenRecord, error) {
	tokens, err := queryAll[APITokenRecord](ctx, s.db, `
		SELECT `+apiTokenColumns+` FROM api_tokens WHERE `+activeAPITokens+` AND username = $1 ORDER BY created_at DESC
	`, username)
	if err != nil {
		return nil, fmt.Errorf("list api tokens: %w", err)
	}

	return tokens, nil
}

// RevokeAPIToken stops username's token id working at once, or returns
// ErrAPITokenNotFound.
func (s *Store) RevokeAPIToken(ctx context.Context, username string, id uuid.UUID) error {
	hashes, err := queryColumn[string](ctx, s.db, `
		UPDATE api_tokens SET revoked_at = now()
		WHERE id = $1 AND username = $2 AND revoked_at IS NULL
		RETURNING token_hash
	`, id, username)
	if err != nil {
		return fmt.Errorf("revoke api token: %w", err)
	}

	if len(hashes) == 0 {
		return ErrAPITokenNotFound
	}

	for _, h := range hashes {
		s.apiTokenCache.invalidate(h)
	}

	return nil
}

// ResolvedAPIToken is who an API token authenticates as.
type ResolvedAPIToken struct {
	ID       uuid.UUID
	Username string
}

type resolvedAPIToken struct {
	token     ResolvedAPIToken
	expiresAt *time.Time
}

// ResolveAPIToken returns ErrInvalidAPIToken for a malformed, unknown, revoked
// or expired token. Results are cached, since this runs on every request that
// carries one: revoking drops the entry at once, a deleted user's tokens stop
// within cacheTTL. The owner's permissions aren't part of the result, so
// changes to them apply on the next request.
func (s *Store) ResolveAPIToken(ctx context.Context, token string) (ResolvedAPIToken, error) {
	if !strings.HasPrefix(token, APITokenPrefix) {
		return ResolvedAPIToken{}, ErrInvalidAPIToken
	}

	hash := hashOpaqueToken(token)

	if v, ok := s.apiTokenCache.get(hash); ok {
		if v.expiresAt != nil && !time.Now().Before(*v.expiresAt) {
			return ResolvedAPIToken{}, ErrInvalidAPIToken
		}

		return v.token, nil
	}

	rec, err := queryOne[APITokenRecord](ctx, s.db, `
		SELECT `+apiTokenColumns+` FROM api_tokens WHERE token_hash = $1 AND `+activeAPITokens, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResolvedAPIToken{}, ErrInvalidAPIToken
	}

	if err != nil {
		return ResolvedAPIToken{}, fmt.Errorf("resolve api token: %w", err)
	}

	resolved := ResolvedAPIToken{ID: rec.ID, Username: rec.Username}
	s.apiTokenCache.set(hash, resolvedAPIToken{token: resolved, expiresAt: rec.ExpiresAt})

	return resolved, nil
}
