package store

import (
	"context"
	"crypto/rand"
	"crypto/sha3"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// MCPTokenPrefix starts every MCP token. It lets the /mcp endpoint tell an
// MCP token from a JWT without a database lookup, and lets secret scanners
// recognize a leaked one.
const MCPTokenPrefix = "tsmcp_"

const (
	// mcpTokenBytes is how much crypto/rand entropy backs each MCP token.
	mcpTokenBytes = 32
	// mcpTokenHintLen is how many trailing characters of a token are kept
	// in clear, so its owner can tell their tokens apart.
	mcpTokenHintLen = 4
	// MaxMCPTokensPerUser caps the active MCP tokens a user may hold, so a
	// script stuck in a loop can't fill the table.
	MaxMCPTokensPerUser = 25
)

var (
	// ErrInvalidMCPToken is returned when an MCP token is unknown, revoked or expired.
	ErrInvalidMCPToken = errors.New("invalid, revoked or expired mcp token")
	// ErrMCPTokenNotFound is returned when looking up a specific token by id finds no row.
	ErrMCPTokenNotFound = errors.New("mcp token not found")
	// ErrTooManyMCPTokens is returned when a user already holds MaxMCPTokensPerUser active tokens.
	ErrTooManyMCPTokens = fmt.Errorf("a user may hold at most %d mcp tokens", MaxMCPTokensPerUser)
)

// MCPTokenRecord is the persisted (non-secret) form of an MCP token: a
// long-lived bearer token that authenticates its owner on the read-only
// /mcp endpoint and nowhere else. Only the token's SHA3-256 digest is
// stored; the token itself is shown once, when it is created (see
// CreateMCPToken).
type MCPTokenRecord struct {
	ID        uuid.UUID `json:"id"        gorm:"column:id;type:uuid;primaryKey"`
	Username  string    `json:"username"  gorm:"column:username;not null"`
	Name      string    `json:"name"      gorm:"column:name;not null;default:''"`
	TokenHash string    `json:"-"         gorm:"column:token_hash;not null;uniqueIndex:idx_mcp_tokens_token_hash"`
	// Hint is the token's prefix and last few characters (e.g.
	// "tsmcp_…a1B2"): enough to recognize a token, never to use it.
	Hint       string     `json:"hint"                 gorm:"column:hint;not null;default:''"`
	CreatedAt  time.Time  `json:"createdAt"            gorm:"column:created_at;not null;default:now()"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"  gorm:"column:expires_at"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty" gorm:"column:last_used_at"`
	RevokedAt  *time.Time `json:"-"                    gorm:"column:revoked_at"`
}

// TableName implements the gorm.Tabler interface.
func (MCPTokenRecord) TableName() string { return "mcp_tokens" }

// newMCPTokenValue returns a fresh random MCP token.
func newMCPTokenValue() (string, error) {
	buf := make([]byte, mcpTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate mcp token: %w", err)
	}

	return MCPTokenPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// hashMCPToken returns the hex-encoded SHA3-256 digest of token, the only
// form of it that is stored. A fast hash is enough, as for refresh tokens
// (see hashRefreshToken): the input is 256 bits of random data, not a
// guessable password, and it has to support exact-match lookup.
func hashMCPToken(token string) string {
	sum := sha3.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// mcpTokenHint returns the displayable hint for token.
func mcpTokenHint(token string) string {
	return MCPTokenPrefix + "…" + token[len(token)-mcpTokenHintLen:]
}

// CreateMCPToken issues a new MCP token for username, labeled name, valid
// until expiresAt (nil: until revoked). It returns the stored record and
// the token itself, which is not kept anywhere and can't be retrieved
// again. It returns ErrUserNotFound if username doesn't exist, or
// ErrTooManyMCPTokens if they already hold MaxMCPTokensPerUser active
// tokens.
func (s *Store) CreateMCPToken(ctx context.Context, username, name string, expiresAt *time.Time) (MCPTokenRecord, string, error) {
	token, err := newMCPTokenValue()
	if err != nil {
		return MCPTokenRecord{}, "", err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return MCPTokenRecord{}, "", fmt.Errorf("generate mcp token id: %w", err)
	}

	rec := MCPTokenRecord{
		ID:        id,
		Username:  username,
		Name:      name,
		TokenHash: hashMCPToken(token),
		Hint:      mcpTokenHint(token),
		ExpiresAt: expiresAt,
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Lock the user's row so two concurrent creations can't both pass
		// the count check below.
		var locked string

		lockErr := tx.Raw(`SELECT username FROM users WHERE username = ? FOR UPDATE`, username).Row().Scan(&locked)
		if errors.Is(lockErr, sql.ErrNoRows) {
			return ErrUserNotFound
		}

		if lockErr != nil {
			return fmt.Errorf("lock user: %w", lockErr)
		}

		var active int64
		if err := tx.Model(&MCPTokenRecord{}).Where(activeMCPTokens+" AND username = ?", username).Count(&active).Error; err != nil {
			return fmt.Errorf("count mcp tokens: %w", err)
		}

		if active >= MaxMCPTokensPerUser {
			return ErrTooManyMCPTokens
		}

		if err := tx.Create(&rec).Error; err != nil {
			return fmt.Errorf("create mcp token: %w", err)
		}

		return nil
	})
	if err != nil {
		return MCPTokenRecord{}, "", err
	}

	return rec, token, nil
}

// activeMCPTokens is the WHERE condition matching tokens that still
// authenticate: neither revoked nor expired.
//
//nolint:gosec // G101: a SQL condition, not a credential
const activeMCPTokens = "revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())"

// ListMCPTokens returns username's active MCP tokens, most recently created
// first. Revoked and expired tokens are left out: neither can be used again.
func (s *Store) ListMCPTokens(ctx context.Context, username string) ([]MCPTokenRecord, error) {
	tokens := []MCPTokenRecord{}

	err := s.db.WithContext(ctx).
		Where(activeMCPTokens+" AND username = ?", username).
		Order("created_at DESC").
		Find(&tokens).Error
	if err != nil {
		return nil, fmt.Errorf("list mcp tokens: %w", err)
	}

	return tokens, nil
}

// RevokeMCPToken revokes id, if it belongs to username and isn't already
// revoked, and drops it from the resolution cache so it stops working at
// once. It returns ErrMCPTokenNotFound otherwise.
func (s *Store) RevokeMCPToken(ctx context.Context, username string, id uuid.UUID) error {
	var hashes []string

	res := s.db.WithContext(ctx).Raw(`
		UPDATE mcp_tokens SET revoked_at = now()
		WHERE id = ? AND username = ? AND revoked_at IS NULL
		RETURNING token_hash
	`, id, username).Scan(&hashes)
	if res.Error != nil {
		return fmt.Errorf("revoke mcp token: %w", res.Error)
	}

	if len(hashes) == 0 {
		return ErrMCPTokenNotFound
	}

	for _, h := range hashes {
		s.mcpTokenCache.invalidate(h)
	}

	return nil
}

// resolvedMCPToken is the cached result of resolving a token.
type resolvedMCPToken struct {
	username  string
	expiresAt *time.Time
}

// ResolveMCPToken returns the username token authenticates as. It returns
// ErrInvalidMCPToken if token is malformed, unknown, revoked or expired.
// Results are cached for cacheTTL, keyed by the token's hash, since this
// runs on every MCP request; a revocation through RevokeMCPToken drops the
// entry at once, while a deleted user's tokens stop working within one TTL
// window, as their API keys do. last_used_at is refreshed on each cache
// miss, so at most once per TTL window per token.
func (s *Store) ResolveMCPToken(ctx context.Context, token string) (string, error) {
	if !strings.HasPrefix(token, MCPTokenPrefix) {
		return "", ErrInvalidMCPToken
	}

	hash := hashMCPToken(token)

	if v, ok := s.mcpTokenCache.get(hash); ok {
		if v.expiresAt != nil && !time.Now().Before(*v.expiresAt) {
			return "", ErrInvalidMCPToken
		}

		return v.username, nil
	}

	var (
		id       uuid.UUID
		resolved resolvedMCPToken
	)

	err := s.db.WithContext(ctx).Raw(`
		SELECT id, username, expires_at FROM mcp_tokens WHERE token_hash = ? AND `+activeMCPTokens,
		hash).Row().Scan(&id, &resolved.username, &resolved.expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalidMCPToken
	}

	if err != nil {
		return "", fmt.Errorf("resolve mcp token: %w", err)
	}

	s.mcpTokenCache.set(hash, resolved)
	s.touchMCPTokenLastUsed(ctx, id)

	return resolved.username, nil
}

// touchMCPTokenLastUsed best-effort records that id was just used, logging
// rather than propagating a failure: it's observability, so it must never
// fail an authenticated request.
func (s *Store) touchMCPTokenLastUsed(ctx context.Context, id uuid.UUID) {
	if err := s.db.WithContext(ctx).Exec(`UPDATE mcp_tokens SET last_used_at = now() WHERE id = ?`, id).Error; err != nil {
		log.Printf("touch mcp token last_used_at for %s: %v", id, err)
	}
}
