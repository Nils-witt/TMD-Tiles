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

// errNoLogoutTarget is returned by RevokeOIDCLoginSessions when it's given
// neither a subject nor a session id, which would otherwise match every
// session there is.
var errNoLogoutTarget = errors.New("revoke oidc login sessions: subject or sid is required")

// loginSessionModel is the GORM-mapped form of one row in login_sessions.
// A login session is what one sign-in (password or OIDC) establishes: every
// refresh token rotated from that sign-in, and every login JWT issued along
// the way (as its "sid" claim), belongs to it. Revoking the session ends
// all of them at once, which is what OIDC back-channel logout needs, since
// login JWTs are otherwise stateless until they expire.
type loginSessionModel struct {
	ID       uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	Username string    `gorm:"column:username;not null"`
	// OIDCSID is the identity provider's session id (the ID token's "sid"
	// claim) for a session established through OIDC login, so a
	// back-channel logout naming that sid can find it. It's '' for a
	// password login, or for an OIDC login whose provider sends no sid.
	OIDCSID   string     `gorm:"column:oidc_sid;not null;default:''"`
	CreatedAt time.Time  `gorm:"column:created_at;not null;default:now()"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
}

func (loginSessionModel) TableName() string { return "login_sessions" }

// NewLoginSession is a freshly started login session, as returned by
// CreateLoginSession: its id (for the login JWT's "sid" claim) and its first
// refresh token.
type NewLoginSession struct {
	ID                    uuid.UUID
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
}

// CreateLoginSession starts a new login session for username and issues its
// first refresh token, valid for refreshTTL. oidcSID is the identity
// provider's session id for an OIDC login (see loginSessionModel.OIDCSID),
// or "" for a password login.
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

// insertLoginSession inserts a new, active login session for username
// within tx and returns its id. Session ids are UUIDv7, so they index in
// creation order.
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

// LoginSessionActive reports whether the login session id exists and hasn't
// been revoked. It runs on every request authenticated with a login JWT
// (see jwt.ParseBearerToken), so results are cached for cacheTTL. A
// revocation through this Store drops its entries at once; one made by
// another replica sharing the database takes effect here within cacheTTL.
func (s *Store) LoginSessionActive(ctx context.Context, id uuid.UUID) (bool, error) {
	if active, ok := s.loginSessionCache.get(id); ok {
		return active, nil
	}

	var (
		revokedAt *time.Time
		active    bool
	)

	// A session that doesn't exist (e.g. deleted along with its user) is
	// as inactive as a revoked one.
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

// RevokeOIDCLoginSessions revokes the login sessions an OIDC back-channel
// logout token names, together with their refresh tokens, and returns how
// many sessions it revoked. At least one of subject and sid must be set:
//
//   - sid alone revokes the sessions established under that identity
//     provider session.
//   - subject alone revokes every session of the account linked to that
//     subject (see FindUserByOIDCSubject), however it signed in.
//   - both revoke only that account's sessions under that sid.
//
// Only sessions created at or before issuedBefore are revoked. The caller
// passes the logout token's issue time, so a replayed logout token can never
// end a session started after the logout it announced.
//
// A subject with no linked account, or a sid no session carries, is not an
// error: there is simply nothing to revoke.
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

// revokeSessionRefreshTokens revokes every still-active refresh token of
// sessions within tx. RotateRefreshToken already refuses a token whose
// session is revoked, so this is defense in depth that also keeps
// refresh_tokens itself an accurate record of which tokens still work.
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
