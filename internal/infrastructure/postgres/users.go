package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-kit/tokens"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

const userColumns = `id, username, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
	can_view_all, can_view_all_versions, is_admin, oidc_issuer, oidc_subject, created_at`

// insertUser writes every permission flag, so the columns' legacy defaults
// (true) never apply, and returns u as stored.
func insertUser(ctx context.Context, q querier, u domain.UserRecord) (domain.UserRecord, error) {
	return queryOne[domain.UserRecord](ctx, q, `
		INSERT INTO users (username, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
			can_view_all, can_view_all_versions, is_admin, oidc_issuer, oidc_subject)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING `+userColumns,
		u.Username, u.CanCreate, u.CanEdit, u.CanDelete, u.CanEditGeoObjects, u.CanDeleteGeoObjects,
		u.CanViewAll, u.CanViewAllVersions, u.IsAdmin, u.OIDCIssuer, u.OIDCSubject)
}

// addUserFilter adds f's set filters to c.
func (c *conds) addUserFilter(f domain.UserFilter) {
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
func (s *Store) ListUsers(ctx context.Context, filter domain.UserFilter) ([]domain.UserRecord, error) {
	var c conds

	c.addUserFilter(filter)

	users, err := queryAll[domain.UserRecord](ctx, s.db, `SELECT `+userColumns+` FROM users`+c.where()+` ORDER BY created_at ASC`, c.args...)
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

// certificateName is a client certificate's common name, compared with the
// usernames or with the email addresses.
type certificateName struct {
	email bool
	name  string
}

// FindUserByCommonName returns the account whose username a client
// certificate's common name is, or ErrUserNotFound. Case doesn't matter, as in
// Universam's API; a name matching several accounts only in another case
// belongs to none. The sync account and service accounts are never found: no
// person holds them, nor is a disabled account. Results are cached, since every tile request with a
// certificate needs one.
func (s *Store) FindUserByCommonName(ctx context.Context, commonName string) (string, error) {
	return s.findCertificateUser(ctx, certificateName{name: commonName}, `lower(username) = lower($1)`)
}

// FindUserByEmail is FindUserByCommonName for a common name that is an email
// address. An address several accounts have belongs to none.
func (s *Store) FindUserByEmail(ctx context.Context, email string) (string, error) {
	return s.findCertificateUser(ctx, certificateName{email: true, name: email}, `email <> '' AND lower(email) = lower($1)`)
}

// findCertificateUser looks key up by condition, a constant of the callers.
func (s *Store) findCertificateUser(ctx context.Context, key certificateName, condition string) (string, error) {
	username, ok := s.commonNameCache.get(key)
	if !ok {
		matches, err := queryColumn[string](ctx, s.db,
			`SELECT username FROM users WHERE `+condition+` AND oidc_subject <> '' AND oidc_subject NOT LIKE 'service:%' AND disabled_at IS NULL`, key.name)
		if err != nil {
			return "", fmt.Errorf("find the user of a certificate: %w", err)
		}

		if !key.email && slices.Contains(matches, key.name) {
			username = key.name
		} else if len(matches) == 1 {
			username = matches[0]
		}

		s.commonNameCache.set(key, username)
	}

	if username == "" {
		return "", domain.ErrUserNotFound
	}

	return username, nil
}

// SetUserEmail stores the email address the provider names for username.
func (s *Store) SetUserEmail(ctx context.Context, username, email string) error {
	tag, err := s.db.Exec(ctx, `UPDATE users SET email = $2 WHERE username = $1 AND email <> $2`, username, email)
	if err != nil {
		return fmt.Errorf("set user email: %w", err)
	}

	if tag.RowsAffected() > 0 {
		s.commonNameCache.clear()
	}

	return nil
}

// DisableUser keeps certificates from finding the account of the OIDC subject,
// disabled in the directory at at. A subject without an account needs nothing:
// its token would have to be issued before at to create one, and expires soon.
func (s *Store) DisableUser(ctx context.Context, subject string, at time.Time) error {
	if _, err := s.db.Exec(ctx, `UPDATE users SET disabled_at = $2 WHERE oidc_subject = $1 AND oidc_subject <> ''`, subject, at); err != nil {
		return fmt.Errorf("disable user: %w", err)
	}

	s.commonNameCache.clear()

	return nil
}

// EnableUser undoes DisableUser for a user who got an access token at
// issuedAt, after they were disabled: the provider lets them in again.
func (s *Store) EnableUser(ctx context.Context, username string, issuedAt time.Time) error {
	tag, err := s.db.Exec(ctx, `UPDATE users SET disabled_at = NULL WHERE username = $1 AND disabled_at < $2`, username, issuedAt)
	if err != nil {
		return fmt.Errorf("enable user: %w", err)
	}

	if tag.RowsAffected() > 0 {
		s.commonNameCache.clear()
	}

	return nil
}

// UpdateUser returns ErrUserNotFound.
func (s *Store) UpdateUser(ctx context.Context, username string, perms domain.Permissions) (domain.UserRecord, error) {
	u, err := queryOne[domain.UserRecord](ctx, s.db, `
		UPDATE users SET can_create = $2, can_edit = $3, can_delete = $4, can_edit_geo_objects = $5,
			can_delete_geo_objects = $6, can_view_all = $7, can_view_all_versions = $8, is_admin = $9
		WHERE username = $1
		RETURNING `+userColumns,
		username, perms.CanCreate, perms.CanEdit, perms.CanDelete, perms.CanEditGeoObjects,
		perms.CanDeleteGeoObjects, perms.CanViewAll, perms.CanViewAllVersions, perms.IsAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.UserRecord{}, domain.ErrUserNotFound
	}

	if err != nil {
		return domain.UserRecord{}, fmt.Errorf("update user: %w", err)
	}

	s.permsCache.invalidate(username)

	return u, nil
}

// EnsureSyncUser creates the SyncUsername account if needed, so callers can
// call it unconditionally. The account has no OIDC subject, so it can never
// sign in, and no permissions, since the sync workers call the store directly.
func (s *Store) EnsureSyncUser(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO users (username, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
			can_view_all, can_view_all_versions, is_admin)
		VALUES ($1, $2, $2, $2, $2, $2, $2, $2, $2)
		ON CONFLICT DO NOTHING
	`, domain.SyncUsername, false)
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
		return domain.ErrUserNotFound
	}

	if err != nil {
		if isPgErrCode(err, "23503") {
			return domain.ErrUserOwnsMaps
		}

		return fmt.Errorf("delete user: %w", err)
	}

	// The deletion cascades to username's grants and API keys. A sign-in can
	// provision the username again at once, which must not revive them.
	s.permsCache.invalidate(username)
	s.commonNameCache.clear()
	s.mapPermCache.invalidateWhere(func(k mapPermKey) bool { return k.username == username })
	s.apiKeyCache.clear()
	s.apiKeyScopeCache.clear()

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
