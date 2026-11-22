package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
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
	// OIDCSID is '' for a provider that sends no sid.
	OIDCSID   string     `gorm:"column:oidc_sid;not null;default:''"`
	CreatedAt time.Time  `gorm:"column:created_at;not null;default:now()"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
}

func (loginSessionModel) TableName() string { return "login_sessions" }

// DefaultSessionLifetimes ends a session a week after sign-in, or a day after
// it was last refreshed, whichever comes first.
var DefaultSessionLifetimes = SessionLifetimes{Max: 7 * 24 * time.Hour, Idle: 24 * time.Hour}

// SessionLifetimes bound how long a login session lasts.
type SessionLifetimes struct {
	// Max caps a session's age from sign-in, however often it is refreshed.
	Max time.Duration
	// Idle is each refresh token's lifetime, so a session that isn't
	// refreshed within it ends.
	Idle time.Duration
}

// Validate rejects non-positive lifetimes and an Idle longer than Max.
func (l SessionLifetimes) Validate() error {
	if l.Max <= 0 || l.Idle <= 0 {
		return fmt.Errorf("session lifetimes must be positive, got max %s and idle %s", l.Max, l.Idle)
	}

	if l.Idle > l.Max {
		return fmt.Errorf("session idle timeout %s exceeds the max lifetime %s", l.Idle, l.Max)
	}

	return nil
}

// refreshTokenExpiry gives a refresh token issued at now in a session started
// at sessionStart Idle to live, but never past the session's end.
func (l SessionLifetimes) refreshTokenExpiry(now, sessionStart time.Time) time.Time {
	expiresAt := now.Add(l.Idle)
	if sessionEnd := sessionStart.Add(l.Max); sessionEnd.Before(expiresAt) {
		return sessionEnd
	}

	return expiresAt
}

// NewLoginSession is a started login session. Its ID goes into the login
// JWT's "sid" claim.
type NewLoginSession struct {
	ID                    uuid.UUID
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
	// ExpiresAt is the session's end, which refreshing can't extend.
	ExpiresAt time.Time
}

// CreateLoginSession starts a login session with its first refresh token.
// oidcSID is "" for a provider that sends no sid.
func (s *Store) CreateLoginSession(ctx context.Context, username, oidcSID string, lifetimes SessionLifetimes) (NewLoginSession, error) {
	var created NewLoginSession

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		id, startedAt, err := insertLoginSession(tx, username, oidcSID)
		if err != nil {
			return err
		}

		expiresAt := lifetimes.refreshTokenExpiry(startedAt, startedAt)

		token, err := insertRefreshToken(tx, username, id, expiresAt)
		if err != nil {
			return err
		}

		created = NewLoginSession{
			ID:                    id,
			RefreshToken:          token,
			RefreshTokenExpiresAt: expiresAt,
			ExpiresAt:             startedAt.Add(lifetimes.Max),
		}

		return nil
	})
	if err != nil {
		return NewLoginSession{}, fmt.Errorf("create login session: %w", err)
	}

	return created, nil
}

// insertLoginSession sets created_at from this process's clock, which the
// session's lifetime is later measured against.
func insertLoginSession(tx *gorm.DB, username, oidcSID string) (id uuid.UUID, startedAt time.Time, err error) {
	id, err = uuid.NewV7()
	if err != nil {
		return uuid.Nil, time.Time{}, fmt.Errorf("generate login session id: %w", err)
	}

	startedAt = time.Now()

	ls := loginSessionModel{ID: id, Username: username, OIDCSID: oidcSID, CreatedAt: startedAt}
	if err := tx.Create(&ls).Error; err != nil {
		return uuid.Nil, time.Time{}, fmt.Errorf("insert login session: %w", err)
	}

	return id, startedAt, nil
}

// RevokeLoginSession ends the login session refreshToken belongs to, with all
// its refresh tokens and login JWTs, as signing out does, and returns the
// session's account. A token that was already rotated still names its
// session, so it ends it too: whoever holds an old token of a session may end
// it, never continue it. It returns ErrInvalidRefreshToken for an unknown
// token.
func (s *Store) RevokeLoginSession(ctx context.Context, refreshToken string) (username string, err error) {
	hash := hashRefreshToken(refreshToken)

	var sessionID uuid.NullUUID

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scanErr := tx.Raw(`SELECT username, session_id FROM refresh_tokens WHERE token_hash = ?`, hash).
			Row().Scan(&username, &sessionID)
		if errors.Is(scanErr, sql.ErrNoRows) {
			return ErrInvalidRefreshToken
		}

		if scanErr != nil {
			return fmt.Errorf("look up refresh token: %w", scanErr)
		}

		// A token from before login sessions existed is its own session.
		if !sessionID.Valid {
			return tx.Model(&refreshTokenModel{}).
				Where("token_hash = ? AND revoked_at IS NULL", hash).
				Update("revoked_at", gorm.Expr("now()")).Error
		}

		err := tx.Model(&loginSessionModel{}).
			Where("id = ? AND revoked_at IS NULL", sessionID.UUID).
			Update("revoked_at", gorm.Expr("now()")).Error
		if err != nil {
			return fmt.Errorf("revoke login session: %w", err)
		}

		return revokeSessionRefreshTokens(tx, []loginSessionModel{{ID: sessionID.UUID}})
	})
	if errors.Is(err, ErrInvalidRefreshToken) {
		return "", ErrInvalidRefreshToken
	}

	if err != nil {
		return "", fmt.Errorf("revoke login session: %w", err)
	}

	if sessionID.Valid {
		s.loginSessionCache.invalidate(sessionID.UUID)
	}

	return username, nil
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
// with their refresh tokens:
//
//   - sid alone: the sessions under that provider session.
//   - subject alone: every session of the account linked to it.
//   - both: that account's sessions under that sid.
//
// Only sessions created at or before issuedBefore are revoked, so a replayed
// logout token can't end a later session. It returns the users signed out, to
// close their live connections: those whose sessions it revoked, and the
// account linked to subject, whose provider access tokens the logout revokes
// too. Nothing to revoke is not an error.
func (s *Store) RevokeOIDCLoginSessions(ctx context.Context, subject, sid string, issuedBefore time.Time) ([]string, error) {
	if subject == "" && sid == "" {
		return nil, errNoLogoutTarget
	}

	var username string

	if subject != "" {
		var err error

		username, err = s.FindUserByOIDCSubject(ctx, subject)
		if errors.Is(err, ErrUserNotFound) {
			return nil, nil
		}

		if err != nil {
			return nil, fmt.Errorf("revoke oidc login sessions: %w", err)
		}
	}

	var revoked []loginSessionModel

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&revoked).
			Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}, {Name: "username"}}}).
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
		return nil, fmt.Errorf("revoke oidc login sessions: %w", err)
	}

	signedOut := make([]string, 0, len(revoked)+1)
	if username != "" {
		signedOut = append(signedOut, username)
	}

	for _, ls := range revoked {
		s.loginSessionCache.invalidate(ls.ID)

		if !slices.Contains(signedOut, ls.Username) {
			signedOut = append(signedOut, ls.Username)
		}
	}

	return signedOut, nil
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
