package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-kit/tokens"
)

var (
	// ErrUserNotFound reports a missing user.
	ErrUserNotFound = errors.New("user not found")
	// ErrUserOwnsMaps refuses deleting a user who owns maps; transfer them
	// first with UpdateMapOwner.
	ErrUserOwnsMaps = errors.New("user owns one or more maps")
)

// SyncUsername owns everything internal/sync mirrors: one account for all
// remotes, so ownership stays stable if a remote is renamed or removed.
const SyncUsername = "sync"

// UserRecord is a user account.
type UserRecord struct {
	// ID is only referenced by maps.owner_id; everything else keys off
	// Username.
	ID                  int64     `json:"-" db:"id"`
	Username            string    `json:"username" db:"username"`
	CanCreate           bool      `json:"canCreate" db:"can_create"`
	CanEdit             bool      `json:"canEdit" db:"can_edit"`
	CanDelete           bool      `json:"canDelete" db:"can_delete"`
	CanEditGeoObjects   bool      `json:"canEditGeoObjects" db:"can_edit_geo_objects"`
	CanDeleteGeoObjects bool      `json:"canDeleteGeoObjects" db:"can_delete_geo_objects"`
	CanViewAll          bool      `json:"canViewAll" db:"can_view_all"`
	CanViewAllVersions  bool      `json:"canViewAllVersions" db:"can_view_all_versions"`
	IsAdmin             bool      `json:"isAdmin" db:"is_admin"`
	OIDCIssuer          string    `json:"-" db:"oidc_issuer"`
	OIDCSubject         string    `json:"-" db:"oidc_subject"`
	CreatedAt           time.Time `json:"createdAt" db:"created_at"`
}

const userColumns = `id, username, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
	can_view_all, can_view_all_versions, is_admin, oidc_issuer, oidc_subject, created_at`

// insertUser writes every permission flag, so the columns' legacy defaults
// (true) never apply, and returns u as stored.
func insertUser(ctx context.Context, q querier, u UserRecord) (UserRecord, error) {
	return queryOne[UserRecord](ctx, q, `
		INSERT INTO users (username, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
			can_view_all, can_view_all_versions, is_admin, oidc_issuer, oidc_subject)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING `+userColumns,
		u.Username, u.CanCreate, u.CanEdit, u.CanDelete, u.CanEditGeoObjects, u.CanDeleteGeoObjects,
		u.CanViewAll, u.CanViewAllVersions, u.IsAdmin, u.OIDCIssuer, u.OIDCSubject)
}

// UserFilter filters ListUsers; its zero value matches every user.
type UserFilter struct {
	Search              string // substring match against username, case-insensitive
	IsAdmin             *bool
	CanCreate           *bool
	CanEdit             *bool
	CanDelete           *bool
	CanEditGeoObjects   *bool
	CanDeleteGeoObjects *bool
	CanViewAll          *bool
	CanViewAllVersions  *bool
}

// apply adds f's set filters to c.
func (f UserFilter) apply(c *conds) {
	if f.Search != "" {
		c.add("username ILIKE " + c.arg("%"+f.Search+"%"))
	}

	flags := []struct {
		column string
		value  *bool
	}{
		{"is_admin", f.IsAdmin},
		{"can_create", f.CanCreate},
		{"can_edit", f.CanEdit},
		{"can_delete", f.CanDelete},
		{"can_edit_geo_objects", f.CanEditGeoObjects},
		{"can_delete_geo_objects", f.CanDeleteGeoObjects},
		{"can_view_all", f.CanViewAll},
		{"can_view_all_versions", f.CanViewAllVersions},
	}

	for _, flag := range flags {
		if flag.value != nil {
			c.add(flag.column + " = " + c.arg(*flag.value))
		}
	}
}

// ListUsers returns the users matching filter, oldest first.
func (s *Store) ListUsers(ctx context.Context, filter UserFilter) ([]UserRecord, error) {
	var c conds

	filter.apply(&c)

	users, err := queryAll[UserRecord](ctx, s.db, `SELECT `+userColumns+` FROM users`+c.where()+` ORDER BY created_at ASC`, c.args...)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}

	return users, nil
}

// ListUsernames returns every username, sorted, for the sharing dialog, which
// mustn't see what each account may do.
func (s *Store) ListUsernames(ctx context.Context) ([]string, error) {
	usernames, err := queryColumn[string](ctx, s.db, `SELECT username FROM users ORDER BY username`)
	if err != nil {
		return nil, fmt.Errorf("list usernames: %w", err)
	}

	return usernames, nil
}

// OwnsAnyMap reports whether username owns at least one map, which makes them
// someone who shares maps.
func (s *Store) OwnsAnyMap(ctx context.Context, username string) (bool, error) {
	var owns bool

	err := s.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM maps JOIN users ON users.id = maps.owner_id WHERE users.username = $1)
	`, username).Scan(&owns)
	if err != nil {
		return false, fmt.Errorf("check map ownership: %w", err)
	}

	return owns, nil
}

// UpdateUser returns ErrUserNotFound.
func (s *Store) UpdateUser(ctx context.Context, username string, perms Permissions) (UserRecord, error) {
	u, err := queryOne[UserRecord](ctx, s.db, `
		UPDATE users SET can_create = $2, can_edit = $3, can_delete = $4, can_edit_geo_objects = $5,
			can_delete_geo_objects = $6, can_view_all = $7, can_view_all_versions = $8, is_admin = $9
		WHERE username = $1
		RETURNING `+userColumns,
		username, perms.CanCreate, perms.CanEdit, perms.CanDelete, perms.CanEditGeoObjects,
		perms.CanDeleteGeoObjects, perms.CanViewAll, perms.CanViewAllVersions, perms.IsAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserRecord{}, ErrUserNotFound
	}

	if err != nil {
		return UserRecord{}, fmt.Errorf("update user: %w", err)
	}

	s.permsCache.invalidate(username)

	return u, nil
}

// EnsureSyncUser creates the SyncUsername account if needed, so callers can
// call it unconditionally. The account has no OIDC subject, so it can never
// sign in, and no permissions, since internal/sync calls the store directly.
func (s *Store) EnsureSyncUser(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO users (username, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
			can_view_all, can_view_all_versions, is_admin)
		VALUES ($1, $2, $2, $2, $2, $2, $2, $2, $2)
		ON CONFLICT DO NOTHING
	`, SyncUsername, false)
	if err != nil {
		return fmt.Errorf("ensure sync user: %w", err)
	}

	return nil
}

// DeleteUser returns ErrUserNotFound or ErrUserOwnsMaps.
func (s *Store) DeleteUser(ctx context.Context, username string) error {
	var subject string

	err := s.db.QueryRow(ctx, `DELETE FROM users WHERE username = $1 RETURNING oidc_subject`, username).Scan(&subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	}

	if err != nil {
		if isPgErrCode(err, "23503") {
			return ErrUserOwnsMaps
		}

		return fmt.Errorf("delete user: %w", err)
	}

	s.permsCache.invalidate(username)

	// tmd-kit's tokens name their owner by OIDC subject, not by a foreign
	// key: without this, the user's next sign-in would provision the
	// account afresh and bring their tokens back to life.
	if subject != "" {
		if _, err := tokens.NewStore(s.db).RevokeOwner(ctx, subject); err != nil {
			return fmt.Errorf("delete user: revoke tokens: %w", err)
		}
	}

	return nil
}
