package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// errNoLogoutTarget prevents matching every session.
var errNoLogoutTarget = errors.New("revoke oidc login sessions: subject or sid is required")

// loginSessionModel groups one sign-in's refresh tokens and login JWTs, so
// revoking it ends them all at once, as OIDC back-channel logout needs.
type loginSessionModel struct {
	ID       uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	Username string    `gorm:"column:username;not null"`
	// OIDCSID is '' for a password login or a provider that sends no sid.
	OIDCSID   string     `gorm:"column:oidc_sid;not null;default:''"`
	CreatedAt time.Time  `gorm:"column:created_at;not null;default:now()"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
}

func (loginSessionModel) TableName() string { return "login_sessions" }

// NewLoginSession is a started login session. Its ID goes into the login
// JWT's "sid" claim.
type NewLoginSession struct {
	ID                    uuid.UUID
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
}

// CreateLoginSession starts a login session with its first refresh token.
// oidcSID is "" for a password login.
func (s *Store) CreateLoginSession(ctx context.Context, username, oidcSID string, refreshTTL time.Duration) (NewLoginSession, error) {
	var created NewLoginSession

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		id, err := insertLoginSession(tx, username, oidcSID)
		if err != nil {
			return err
		}

		token, expiresAt, err := insertRefreshToken(tx, username, id, refreshTTL)
		if err != nil {
			return err
		}

		created = NewLoginSession{ID: id, RefreshToken: token, RefreshTokenExpiresAt: expiresAt}

		return nil
	})
	if err != nil {
		return NewLoginSession{}, fmt.Errorf("create login session: %w", err)
	}

	return created, nil
}

func insertLoginSession(tx *gorm.DB, username, oidcSID string) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate login session id: %w", err)
	}

	ls := loginSessionModel{ID: id, Username: username, OIDCSID: oidcSID}
	if err := tx.Create(&ls).Error; err != nil {
		return uuid.Nil, fmt.Errorf("insert login session: %w", err)
	}

	return id, nil
}

// LoginSessionActive runs on every login-JWT request, so results are cached. A
// revocation through this Store takes effect at once; one by another replica
// within cacheTTL.
func (s *Store) LoginSessionActive(ctx context.Context, id uuid.UUID) (bool, error) {
	if active, ok := s.loginSessionCache.get(id); ok {
		return active, nil
	}

	var (
		revokedAt *time.Time
		active    bool
	)

	// A session that doesn't exist (e.g. deleted with its user) is inactive.
	err := s.db.WithContext(ctx).Raw(`SELECT revoked_at FROM login_sessions WHERE id = ?`, id).Row().Scan(&revokedAt)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		active = false
	case err != nil:
		return false, fmt.Errorf("look up login session: %w", err)
	default:
		active = revokedAt == nil
	}

	s.loginSessionCache.set(id, active)

	return active, nil
}

// RevokeOIDCLoginSessions revokes the sessions a back-channel logout names,
// with their refresh tokens, and returns how many it revoked:
//
//   - sid alone: the sessions under that provider session.
//   - subject alone: every session of the account linked to it.
//   - both: that account's sessions under that sid.
//
// Only sessions created at or before issuedBefore are revoked, so a replayed
// logout token can't end a later session. Nothing to revoke is not an error.
func (s *Store) RevokeOIDCLoginSessions(ctx context.Context, subject, sid string, issuedBefore time.Time) (int, error) {
	if subject == "" && sid == "" {
		return 0, errNoLogoutTarget
	}

	var username string

	if subject != "" {
		var err error

		username, err = s.FindUserByOIDCSubject(ctx, subject)
		if errors.Is(err, ErrUserNotFound) {
			return 0, nil
		}

		if err != nil {
			return 0, fmt.Errorf("revoke oidc login sessions: %w", err)
		}
	}

	var revoked []loginSessionModel

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&revoked).
			Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
			Where("revoked_at IS NULL AND created_at <= ?", issuedBefore)

		if sid != "" {
			q = q.Where("oidc_sid = ?", sid)
		}

		if username != "" {
			q = q.Where("username = ?", username)
		}

		if err := q.Update("revoked_at", gorm.Expr("now()")).Error; err != nil {
			return fmt.Errorf("revoke login sessions: %w", err)
		}

		return revokeSessionRefreshTokens(tx, revoked)
	})
	if err != nil {
		return 0, fmt.Errorf("revoke oidc login sessions: %w", err)
	}

	for _, ls := range revoked {
		s.loginSessionCache.invalidate(ls.ID)
	}

	return len(revoked), nil
}

// RotateRefreshToken already refuses tokens of revoked sessions; this keeps
// refresh_tokens an accurate record too.
func revokeSessionRefreshTokens(tx *gorm.DB, sessions []loginSessionModel) error {
	if len(sessions) == 0 {
		return nil
	}

	ids := make([]uuid.UUID, 0, len(sessions))
	for _, ls := range sessions {
		ids = append(ids, ls.ID)
	}

	err := tx.Model(&refreshTokenModel{}).
		Where("session_id IN ? AND revoked_at IS NULL", ids).
		Update("revoked_at", gorm.Expr("now()")).Error
	if err != nil {
		return fmt.Errorf("revoke session refresh tokens: %w", err)
	}

	return nil
}
