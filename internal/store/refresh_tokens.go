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

// ErrInvalidRefreshToken is returned when a refresh token is unknown, expired, or revoked.
var ErrInvalidRefreshToken = errors.New("invalid refresh token")

// refreshTokenModel is the GORM-mapped form of one row in refresh_tokens —
// there's no public record type for it since a refresh token's value is
// only ever returned as a bare string, never a persisted-row shape.
type refreshTokenModel struct {
	TokenHash string `gorm:"column:token_hash;primaryKey"`
	Username  string `gorm:"column:username;not null"`
	// SessionID is the login session (see loginSessionModel) this token
	// continues. It's NULL only for a token issued before login sessions
	// existed; RotateRefreshToken gives those a session when redeemed.
	SessionID *uuid.UUID `gorm:"column:session_id;type:uuid"`
	ExpiresAt time.Time  `gorm:"column:expires_at;not null"`
	CreatedAt time.Time  `gorm:"column:created_at;not null;default:now()"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
}

func (refreshTokenModel) TableName() string { return "refresh_tokens" }

// refreshTokenBytes is how much crypto/rand entropy backs each issued
// refresh token before base64 encoding.
const refreshTokenBytes = 32

// newRefreshTokenValue returns a random, URL-safe refresh token string.
func newRefreshTokenValue() (string, error) {
	buf := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// hashRefreshToken returns the hex-encoded SHA3-256 digest of token. Only
// this digest is ever persisted, so a database leak alone doesn't hand out
// usable refresh tokens; a fast hash (rather than bcrypt) is fine here
// because the input is high-entropy random data, not a low-entropy user
// password, and it must support exact-match lookup in the database.
func hashRefreshToken(token string) string {
	sum := sha3.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// insertRefreshToken issues and stores, within tx, a new refresh token for
// username belonging to login session sessionID, valid for ttl.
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

// RotatedRefreshToken is the outcome of a successful RotateRefreshToken: the
// account and login session the redeemed token belonged to, and the new
// refresh token that replaces it.
type RotatedRefreshToken struct {
	Username  string
	SessionID uuid.UUID
	Token     string
	ExpiresAt time.Time
}

// RotateRefreshToken redeems oldToken for a new refresh token belonging to
// the same user and login session: the old token is revoked and a new one
// issued in the same transaction, so each refresh token is single-use. It
// returns ErrInvalidRefreshToken if oldToken is unknown, expired, or already
// revoked — the last case includes reuse of a previously-rotated token,
// which signals the token was stolen rather than a legitimate double-use —
// or if its login session has been revoked (see RevokeOIDCLoginSessions).
//
// A token issued before login sessions existed has no session; redeeming it
// starts one, so the session it continues becomes revocable from then on.
func (s *Store) RotateRefreshToken(ctx context.Context, oldToken string, ttl time.Duration) (RotatedRefreshToken, error) {
	oldHash := hashRefreshToken(oldToken)

	var rotated RotatedRefreshToken

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var (
			oldExpiresAt   time.Time
			sessionID      uuid.NullUUID
			sessionRevoked bool
		)

		// Checking the session here, not just relying on
		// RevokeOIDCLoginSessions also revoking the session's refresh
		// tokens, closes the race where a rotation commits a new token in
		// between those two statements.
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
