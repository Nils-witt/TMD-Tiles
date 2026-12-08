package postgres

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const minRSAKeyBits = 2048

var (
	// ErrInvalidAPIKey reports an API key JWT naming an unknown or revoked key.
	ErrInvalidAPIKey = errors.New("invalid or revoked api key")
	// ErrAPIKeyNotFound reports a missing API key.
	ErrAPIKeyNotFound = errors.New("api key not found")
	// ErrInvalidPublicKeyPEM reports a public key that isn't a PEM RSA key of
	// at least minRSAKeyBits.
	ErrInvalidPublicKeyPEM = errors.New("public key must be a PEM-encoded RSA public key of at least 2048 bits")
	// ErrAPIKeyIDExists reports an API key id that is already registered.
	ErrAPIKeyIDExists = errors.New("api key id already exists")
)

// APIKeyRecord is an API key. ID is the JWT `kid` its holder signs with; only
// the holder's public key is stored, never a secret.
type APIKeyRecord struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	PublicKeyPEM string     `json:"-" db:"public_key_pem"`
	Username     string     `json:"username" db:"username"`
	Name         string     `json:"name" db:"name"`
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
	CreatedBy    string     `json:"createdBy" db:"created_by"`
	LastUsedAt   *time.Time `json:"lastUsedAt,omitempty" db:"last_used_at"`
	RevokedAt    *time.Time `json:"-" db:"revoked_at"`
	// Scoped, once true, only ever narrows access (see api_key_scopes.go).
	Scoped bool `json:"scoped" db:"scoped"`
}

//nolint:gosec // G101: column names, not a credential
const apiKeyColumns = "id, public_key_pem, username, name, created_at, created_by, last_used_at, revoked_at, scoped"

// validateRSAPublicKeyPEM expects PKIX, as produced by
// x509.MarshalPKIXPublicKey.
func validateRSAPublicKeyPEM(pemStr string) error {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return ErrInvalidPublicKeyPEM
	}

	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPublicKeyPEM, err)
	}

	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok || rsaPub.N.BitLen() < minRSAKeyBits {
		return ErrInvalidPublicKeyPEM
	}

	return nil
}

// CreateAPIKey registers publicKeyPEM (PKIX, RSA of at least minRSAKeyBits) for
// username under id. For a key representing another tile server, id
// must be that server's UUID (see internal/serverid), since it signs its JWTs'
// `kid` with it. It returns ErrInvalidPublicKeyPEM, ErrUserNotFound or
// ErrAPIKeyIDExists.
func (s *Store) CreateAPIKey(ctx context.Context, username, name, createdBy, publicKeyPEM string, id uuid.UUID) (APIKeyRecord, error) {
	if err := validateRSAPublicKeyPEM(publicKeyPEM); err != nil {
		return APIKeyRecord{}, err
	}

	rec := APIKeyRecord{
		ID:           id,
		PublicKeyPEM: publicKeyPEM,
		Username:     username,
		Name:         name,
		CreatedBy:    createdBy,
	}

	err := s.db.QueryRow(ctx, `
		INSERT INTO api_keys (id, public_key_pem, username, name, created_by) VALUES ($1, $2, $3, $4, $5)
		RETURNING created_at
	`, rec.ID, rec.PublicKeyPEM, rec.Username, rec.Name, rec.CreatedBy).Scan(&rec.CreatedAt)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return APIKeyRecord{}, ErrUserNotFound
		}

		if isPgErrCode(err, "23505") {
			return APIKeyRecord{}, ErrAPIKeyIDExists
		}

		return APIKeyRecord{}, fmt.Errorf("create api key: %w", err)
	}

	return rec, nil
}

// ListAPIKeys returns username's non-revoked API keys, newest first.
func (s *Store) ListAPIKeys(ctx context.Context, username string) ([]APIKeyRecord, error) {
	keys, err := queryAll[APIKeyRecord](ctx, s.db, `
		SELECT `+apiKeyColumns+` FROM api_keys WHERE username = $1 AND revoked_at IS NULL ORDER BY created_at DESC
	`, username)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}

	return keys, nil
}

// RevokeAPIKey returns ErrAPIKeyNotFound unless id is username's and not yet
// revoked.
func (s *Store) RevokeAPIKey(ctx context.Context, username string, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `
		UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND username = $2 AND revoked_at IS NULL
	`, id, username)
	if err != nil {
		return fmt.Errorf("revoke api key: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrAPIKeyNotFound
	}

	return nil
}

// apiKeySigningKey also caches the scoped flag, since ResolveAPIKeySigningKey
// fetches the row on every API-key request anyway, sparing apiKeyScopedFlag a
// round trip.
type apiKeySigningKey struct {
	username     string
	publicKeyPEM string
	scoped       bool
}

// ResolveAPIKeySigningKey resolves keyID (the JWT `kid`) to its username and
// public key PEM, or ErrInvalidAPIKey. Results are cached, since this runs on
// every API-key request.
func (s *Store) ResolveAPIKeySigningKey(ctx context.Context, keyID uuid.UUID) (username, publicKeyPEM string, err error) {
	if v, ok := s.apiKeyCache.get(keyID); ok {
		return v.username, v.publicKeyPEM, nil
	}

	var scoped bool

	err = s.db.QueryRow(ctx, `
		SELECT username, public_key_pem, scoped FROM api_keys WHERE id = $1 AND revoked_at IS NULL
	`, keyID).Scan(&username, &publicKeyPEM, &scoped)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrInvalidAPIKey
	}

	if err != nil {
		return "", "", fmt.Errorf("resolve api key signing key: %w", err)
	}

	s.apiKeyCache.set(keyID, apiKeySigningKey{username: username, publicKeyPEM: publicKeyPEM, scoped: scoped})
	s.TouchAPIKeyLastUsed(ctx, keyID)

	return username, publicKeyPEM, nil
}

// apiKeyScopedFlag reuses the apiKeyCache entry when available. It returns
// ErrInvalidAPIKey for an unknown or revoked key.
func (s *Store) apiKeyScopedFlag(ctx context.Context, apiKeyID uuid.UUID) (bool, error) {
	if v, ok := s.apiKeyCache.get(apiKeyID); ok {
		return v.scoped, nil
	}

	var scoped bool

	err := s.db.QueryRow(ctx, `SELECT scoped FROM api_keys WHERE id = $1 AND revoked_at IS NULL`, apiKeyID).Scan(&scoped)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrInvalidAPIKey
	}

	if err != nil {
		return false, fmt.Errorf("get api key scoped flag: %w", err)
	}

	return scoped, nil
}

// TouchAPIKeyLastUsed only logs a failure: it's observability and must never
// fail an authenticated request.
func (s *Store) TouchAPIKeyLastUsed(ctx context.Context, id uuid.UUID) {
	if _, err := s.db.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, id); err != nil {
		slog.Warn("failed to touch api key last_used_at", "api_key_id", id, "error", err)
	}
}
