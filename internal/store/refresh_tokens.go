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
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrInvalidRefreshToken reports an unknown, expired or revoked refresh token.
var ErrInvalidRefreshToken = errors.New("invalid refresh token")

// errRefreshTokenReused marks, inside RotateRefreshToken, a token that was
// already rotated while its session lives on. Callers only see
// ErrInvalidRefreshToken.
var errRefreshTokenReused = fmt.Errorf("%w: already used", ErrInvalidRefreshToken)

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

func insertRefreshToken(tx *gorm.DB, username string, sessionID uuid.UUID, expiresAt time.Time) (string, error) {
	token, err := newRefreshTokenValue()
	if err != nil {
		return "", err
	}

	rt := refreshTokenModel{TokenHash: hashRefreshToken(token), Username: username, SessionID: &sessionID, ExpiresAt: expiresAt}
	if err := tx.Create(&rt).Error; err != nil {
		return "", fmt.Errorf("insert refresh token: %w", err)
	}

	return token, nil
}

// RotatedRefreshToken is the account and login session of the redeemed token,
// plus its replacement.
type RotatedRefreshToken struct {
	Username  string
	SessionID uuid.UUID
	Token     string
	ExpiresAt time.Time
	// SessionExpiresAt is the session's end, which refreshing can't extend.
	SessionExpiresAt time.Time
}

// RotateRefreshToken revokes oldToken and issues its replacement in one
// transaction, so each token is single-use. The replacement lives
// lifetimes.Idle, but never past the session's lifetimes.Max. It returns
// ErrInvalidRefreshToken for an unknown, expired or revoked token or a revoked
// or expired session. Reuse of an already rotated token signals theft, so it
// is also logged and audited. A token without a session gets one, making it
// revocable from then on.
func (s *Store) RotateRefreshToken(ctx context.Context, oldToken string, lifetimes SessionLifetimes) (RotatedRefreshToken, error) {
	oldHash := hashRefreshToken(oldToken)

	var rotated RotatedRefreshToken

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		old, err := lockRefreshToken(tx, oldHash)
		if err != nil {
			return err
		}

		rotated.Username, rotated.SessionID = old.username, old.sessionID.UUID

		now := time.Now()
		if err := old.redeemable(now, lifetimes); err != nil {
			return err
		}

		if err := tx.Model(&refreshTokenModel{}).Where("token_hash = ?", oldHash).Update("revoked_at", gorm.Expr("now()")).Error; err != nil {
			return fmt.Errorf("revoke refresh token: %w", err)
		}

		startedAt := old.sessionStartedAt.Time

		if !old.sessionID.Valid {
			rotated.SessionID, startedAt, err = insertLoginSession(tx, rotated.Username, "")
			if err != nil {
				return err
			}
		}

		rotated.ExpiresAt = lifetimes.refreshTokenExpiry(now, startedAt)
		rotated.SessionExpiresAt = startedAt.Add(lifetimes.Max)
		rotated.Token, err = insertRefreshToken(tx, rotated.Username, rotated.SessionID, rotated.ExpiresAt)

		return err
	})
	if errors.Is(err, errRefreshTokenReused) {
		s.recordRefreshTokenReuse(ctx, rotated.Username, rotated.SessionID)
	}

	if errors.Is(err, ErrInvalidRefreshToken) {
		return RotatedRefreshToken{}, ErrInvalidRefreshToken
	}

	if err != nil {
		return RotatedRefreshToken{}, err
	}

	return rotated, nil
}

// lockedRefreshToken is a refresh token row, locked for rotation, with its
// session's state.
type lockedRefreshToken struct {
	username         string
	expiresAt        time.Time
	sessionID        uuid.NullUUID
	sessionStartedAt sql.NullTime
	isRevoked        bool
	isSessionRevoked bool
}

// lockRefreshToken returns ErrInvalidRefreshToken for an unknown hash.
// Checking the session here closes the race where a rotation commits between
// RevokeOIDCLoginSessions's two statements.
func lockRefreshToken(tx *gorm.DB, hash string) (lockedRefreshToken, error) {
	var t lockedRefreshToken

	err := tx.Raw(`
		SELECT rt.username, rt.expires_at, rt.session_id, ls.created_at, rt.revoked_at IS NOT NULL, ls.revoked_at IS NOT NULL
		FROM refresh_tokens rt
		LEFT JOIN login_sessions ls ON ls.id = rt.session_id
		WHERE rt.token_hash = ?
		FOR UPDATE OF rt
	`, hash).Row().Scan(&t.username, &t.expiresAt, &t.sessionID, &t.sessionStartedAt, &t.isRevoked, &t.isSessionRevoked)
	if errors.Is(err, sql.ErrNoRows) {
		return lockedRefreshToken{}, ErrInvalidRefreshToken
	}

	if err != nil {
		return lockedRefreshToken{}, fmt.Errorf("look up refresh token: %w", err)
	}

	return t, nil
}

// redeemable reports errRefreshTokenReused for a token already rotated within
// a live session, and ErrInvalidRefreshToken for any other reason it can't be
// redeemed at now.
func (t lockedRefreshToken) redeemable(now time.Time, lifetimes SessionLifetimes) error {
	isSessionExpired := t.sessionStartedAt.Valid && !now.Before(t.sessionStartedAt.Time.Add(lifetimes.Max))

	switch {
	case t.isSessionRevoked || isSessionExpired:
		return ErrInvalidRefreshToken
	case t.isRevoked:
		return errRefreshTokenReused
	case now.After(t.expiresAt):
		return ErrInvalidRefreshToken
	}

	return nil
}

// recordRefreshTokenReuse logs and audits a rotated refresh token presented
// again. Either the legitimate client or a thief holds the newer token; which
// one can't be told, so the session itself is left alone.
func (s *Store) recordRefreshTokenReuse(ctx context.Context, username string, sessionID uuid.UUID) {
	slog.WarnContext(ctx, "refresh token reused", "user", username, "session_id", sessionID)
	s.recordAccountChange(ctx, "", "reuse_refresh_token", username, "session="+sessionID.String())
}
