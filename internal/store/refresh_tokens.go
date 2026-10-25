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
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrInvalidRefreshToken reports an unknown, expired or revoked refresh token.
var ErrInvalidRefreshToken = errors.New("invalid refresh token")

type refreshTokenModel struct {
	TokenHash string `gorm:"column:token_hash;primaryKey"`
	Username  string `gorm:"column:username;not null"`
	// SessionID is NULL only for tokens issued before login sessions existed.
	SessionID *uuid.UUID `gorm:"column:session_id;type:uuid"`
	ExpiresAt time.Time  `gorm:"column:expires_at;not null"`
	CreatedAt time.Time  `gorm:"column:created_at;not null;default:now()"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
}

func (refreshTokenModel) TableName() string { return "refresh_tokens" }

const refreshTokenBytes = 32

func newRefreshTokenValue() (string, error) {
	buf := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// hashRefreshToken's digest is all that's stored, so a database leak alone
// yields no usable token. A fast hash is enough for high-entropy input, and it
// allows exact-match lookup.
func hashRefreshToken(token string) string {
	sum := sha3.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func insertRefreshToken(tx *gorm.DB, username string, sessionID uuid.UUID, ttl time.Duration) (token string, expiresAt time.Time, err error) {
	token, err = newRefreshTokenValue()
	if err != nil {
		return "", time.Time{}, err
	}

	expiresAt = time.Now().Add(ttl)

	rt := refreshTokenModel{TokenHash: hashRefreshToken(token), Username: username, SessionID: &sessionID, ExpiresAt: expiresAt}
	if err := tx.Create(&rt).Error; err != nil {
		return "", time.Time{}, fmt.Errorf("insert refresh token: %w", err)
	}

	return token, expiresAt, nil
}

// RotatedRefreshToken is the account and login session of the redeemed token,
// plus its replacement.
type RotatedRefreshToken struct {
	Username  string
	SessionID uuid.UUID
	Token     string
	ExpiresAt time.Time
}

// RotateRefreshToken revokes oldToken and issues its replacement in one
// transaction, so each token is single-use. It returns ErrInvalidRefreshToken
// for an unknown, expired or revoked token (reuse signals theft) or a revoked
// session. A token without a session gets one, making it revocable from then
// on.
func (s *Store) RotateRefreshToken(ctx context.Context, oldToken string, ttl time.Duration) (RotatedRefreshToken, error) {
	oldHash := hashRefreshToken(oldToken)

	var rotated RotatedRefreshToken

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var (
			oldExpiresAt   time.Time
			sessionID      uuid.NullUUID
			sessionRevoked bool
		)

		// Checking the session here closes the race where a rotation commits
		// between RevokeOIDCLoginSessions's two statements.
		scanErr := tx.Raw(`
			SELECT rt.username, rt.expires_at, rt.session_id, ls.revoked_at IS NOT NULL
			FROM refresh_tokens rt
			LEFT JOIN login_sessions ls ON ls.id = rt.session_id
			WHERE rt.token_hash = ? AND rt.revoked_at IS NULL
			FOR UPDATE OF rt
		`, oldHash).Row().Scan(&rotated.Username, &oldExpiresAt, &sessionID, &sessionRevoked)
		if errors.Is(scanErr, sql.ErrNoRows) {
			return ErrInvalidRefreshToken
		}

		if scanErr != nil {
			return fmt.Errorf("look up refresh token: %w", scanErr)
		}

		if sessionRevoked || time.Now().After(oldExpiresAt) {
			return ErrInvalidRefreshToken
		}

		if err := tx.Model(&refreshTokenModel{}).Where("token_hash = ?", oldHash).Update("revoked_at", gorm.Expr("now()")).Error; err != nil {
			return fmt.Errorf("revoke refresh token: %w", err)
		}

		rotated.SessionID = sessionID.UUID
		if !sessionID.Valid {
			id, err := insertLoginSession(tx, rotated.Username, "")
			if err != nil {
				return err
			}

			rotated.SessionID = id
		}

		var err error

		rotated.Token, rotated.ExpiresAt, err = insertRefreshToken(tx, rotated.Username, rotated.SessionID, ttl)

		return err
	})
	if err != nil {
		if errors.Is(err, ErrInvalidRefreshToken) {
			return RotatedRefreshToken{}, ErrInvalidRefreshToken
		}

		return RotatedRefreshToken{}, err
	}

	return rotated, nil
}
