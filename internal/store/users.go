package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	ID                  int64     `json:"-" gorm:"column:id;primaryKey;autoIncrement"`
	Username            string    `json:"username" gorm:"column:username;not null;uniqueIndex"`
	CanCreate           bool      `json:"canCreate" gorm:"column:can_create;not null"`
	CanEdit             bool      `json:"canEdit" gorm:"column:can_edit;not null"`
	CanDelete           bool      `json:"canDelete" gorm:"column:can_delete;not null"`
	CanEditGeoObjects   bool      `json:"canEditGeoObjects" gorm:"column:can_edit_geo_objects;not null"`
	CanDeleteGeoObjects bool      `json:"canDeleteGeoObjects" gorm:"column:can_delete_geo_objects;not null"`
	CanViewAll          bool      `json:"canViewAll" gorm:"column:can_view_all;not null;default:false"`
	CanViewAllVersions  bool      `json:"canViewAllVersions" gorm:"column:can_view_all_versions;not null;default:false"`
	IsAdmin             bool      `json:"isAdmin" gorm:"column:is_admin;not null"`
	OIDCIssuer          string    `json:"-" gorm:"column:oidc_issuer;not null;default:''"`
	OIDCSubject         string    `json:"-" gorm:"column:oidc_subject;not null;default:''"`
	CreatedAt           time.Time `json:"createdAt" gorm:"column:created_at;not null;default:now()"`
}

// TableName implements the gorm.Tabler interface.
func (UserRecord) TableName() string { return "users" }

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

// Scope applies f's set filters as WHERE conditions.
func (f UserFilter) Scope() func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if f.Search != "" {
			db = db.Where("username ILIKE ?", "%"+f.Search+"%")
		}

		if f.IsAdmin != nil {
			db = db.Where("is_admin = ?", *f.IsAdmin)
		}

		if f.CanCreate != nil {
			db = db.Where("can_create = ?", *f.CanCreate)
		}

		if f.CanEdit != nil {
			db = db.Where("can_edit = ?", *f.CanEdit)
		}

		if f.CanDelete != nil {
			db = db.Where("can_delete = ?", *f.CanDelete)
		}

		if f.CanEditGeoObjects != nil {
			db = db.Where("can_edit_geo_objects = ?", *f.CanEditGeoObjects)
		}

		if f.CanDeleteGeoObjects != nil {
			db = db.Where("can_delete_geo_objects = ?", *f.CanDeleteGeoObjects)
		}

		if f.CanViewAll != nil {
			db = db.Where("can_view_all = ?", *f.CanViewAll)
		}

		if f.CanViewAllVersions != nil {
			db = db.Where("can_view_all_versions = ?", *f.CanViewAllVersions)
		}

		return db
	}
}

// ListUsers returns the users matching filter, oldest first.
func (s *Store) ListUsers(ctx context.Context, filter UserFilter) ([]UserRecord, error) {
	users := []UserRecord{}

	err := s.db.WithContext(ctx).Scopes(filter.Scope()).Order("created_at ASC").Find(&users).Error
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}

	return users, nil
}

// ListUsernames returns every username, sorted, for the sharing dialog, which
// mustn't see what each account may do.
func (s *Store) ListUsernames(ctx context.Context) ([]string, error) {
	usernames := []string{}

	if err := s.db.WithContext(ctx).Model(&UserRecord{}).Order("username").Pluck("username", &usernames).Error; err != nil {
		return nil, fmt.Errorf("list usernames: %w", err)
	}

	return usernames, nil
}

// OwnsAnyMap reports whether username owns at least one map, which makes them
// someone who shares maps.
func (s *Store) OwnsAnyMap(ctx context.Context, username string) (bool, error) {
	var owns bool

	err := s.db.WithContext(ctx).Raw(`
		SELECT EXISTS (SELECT 1 FROM maps JOIN users ON users.id = maps.owner_id WHERE users.username = ?)
	`, username).Row().Scan(&owns)
	if err != nil {
		return false, fmt.Errorf("check map ownership: %w", err)
	}

	return owns, nil
}

// UpdateUser returns ErrUserNotFound.
func (s *Store) UpdateUser(ctx context.Context, username string, perms Permissions) (UserRecord, error) {
	updates := map[string]any{
		"can_create":             perms.CanCreate,
		"can_edit":               perms.CanEdit,
		"can_delete":             perms.CanDelete,
		"can_edit_geo_objects":   perms.CanEditGeoObjects,
		"can_delete_geo_objects": perms.CanDeleteGeoObjects,
		"can_view_all":           perms.CanViewAll,
		"can_view_all_versions":  perms.CanViewAllVersions,
		"is_admin":               perms.IsAdmin,
	}

	res := s.db.WithContext(ctx).Model(&UserRecord{}).Where("username = ?", username).Updates(updates)
	if res.Error != nil {
		return UserRecord{}, fmt.Errorf("update user: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return UserRecord{}, ErrUserNotFound
	}

	var u UserRecord
	if err := s.db.WithContext(ctx).Where("username = ?", username).Take(&u).Error; err != nil {
		return UserRecord{}, fmt.Errorf("update user: %w", err)
	}

	s.permsCache.invalidate(username)

	return u, nil
}

// EnsureSyncUser creates the SyncUsername account if needed, so callers can
// call it unconditionally. The account has no OIDC subject, so it can never
// sign in, and no permissions, since internal/sync calls the store directly.
func (s *Store) EnsureSyncUser(ctx context.Context) error {
	u := UserRecord{Username: SyncUsername}

	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&u).Error
	if err != nil {
		return fmt.Errorf("ensure sync user: %w", err)
	}

	return nil
}

// ListLocalUsernames returns the accounts left over from password login, which
// have no OIDC subject and so can no longer sign in, sorted by username. The
// sync account isn't one of them.
func (s *Store) ListLocalUsernames(ctx context.Context) ([]string, error) {
	usernames := []string{}

	err := s.db.WithContext(ctx).Model(&UserRecord{}).
		Where("oidc_subject = '' AND username <> ?", SyncUsername).
		Order("username").
		Pluck("username", &usernames).Error
	if err != nil {
		return nil, fmt.Errorf("list local users: %w", err)
	}

	return usernames, nil
}

// DeleteUser returns ErrUserNotFound or ErrUserOwnsMaps.
func (s *Store) DeleteUser(ctx context.Context, username string) error {
	res := s.db.WithContext(ctx).Where("username = ?", username).Delete(&UserRecord{})
	if res.Error != nil {
		if isPgErrCode(res.Error, "23503") {
			return ErrUserOwnsMaps
		}

		return fmt.Errorf("delete user: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrUserNotFound
	}

	s.permsCache.invalidate(username)

	return nil
}
