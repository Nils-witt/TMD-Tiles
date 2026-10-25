package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrGroupNotFound reports a missing group.
	ErrGroupNotFound = errors.New("group not found")
	// ErrGroupExists reports a group name that is already taken.
	ErrGroupExists = errors.New("group already exists")
)

// GroupRecord is a group whose permissions are OR'd into every member's own.
// Membership is derived from OIDCGroupClaim on every login (see group_membership.go).
type GroupRecord struct {
	ID                  uuid.UUID `json:"id" gorm:"column:id;type:uuid;primaryKey"`
	Name                string    `json:"name" gorm:"column:name;not null;uniqueIndex"`
	CanCreate           bool      `json:"canCreate" gorm:"column:can_create;not null;default:false"`
	CanEdit             bool      `json:"canEdit" gorm:"column:can_edit;not null;default:false"`
	CanDelete           bool      `json:"canDelete" gorm:"column:can_delete;not null;default:false"`
	CanEditGeoObjects   bool      `json:"canEditGeoObjects" gorm:"column:can_edit_geo_objects;not null;default:false"`
	CanDeleteGeoObjects bool      `json:"canDeleteGeoObjects" gorm:"column:can_delete_geo_objects;not null;default:false"`
	CanViewAll          bool      `json:"canViewAll" gorm:"column:can_view_all;not null;default:false"`
	CanViewAllVersions  bool      `json:"canViewAllVersions" gorm:"column:can_view_all_versions;not null;default:false"`
	IsAdmin             bool      `json:"isAdmin" gorm:"column:is_admin;not null;default:false"`
	OIDCGroupClaim      string    `json:"oidcGroupClaim" gorm:"column:oidc_group_claim;not null;default:''"`
	CreatedAt           time.Time `json:"createdAt" gorm:"column:created_at;not null;default:now()"`
	UpdatedAt           time.Time `json:"updatedAt" gorm:"column:updated_at;not null;default:now()"`
	CreatedBy           string    `json:"createdBy" gorm:"column:created_by;not null"`
	UpdatedBy           string    `json:"updatedBy" gorm:"column:updated_by;not null"`
}

// TableName implements the gorm.Tabler interface.
func (GroupRecord) TableName() string { return "groups" }

// GroupFilter filters ListGroups; its zero value matches every group.
type GroupFilter struct {
	Search string // substring match against name, case-insensitive
}

// Scope applies f's set filters as WHERE conditions.
func (f GroupFilter) Scope() func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if f.Search != "" {
			db = db.Where("name ILIKE ?", "%"+f.Search+"%")
		}

		return db
	}
}

// ListGroups returns the groups matching filter, oldest first.
func (s *Store) ListGroups(ctx context.Context, filter GroupFilter) ([]GroupRecord, error) {
	groups := []GroupRecord{}

	err := s.db.WithContext(ctx).Scopes(filter.Scope()).Order("created_at ASC").Find(&groups).Error
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}

	return groups, nil
}

// GroupName is a group as the sharing dialog lists it, without what the group
// grants.
type GroupName struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ListGroupNames returns every group's id and name, sorted by name.
func (s *Store) ListGroupNames(ctx context.Context) ([]GroupName, error) {
	groups := []GroupName{}

	if err := s.db.WithContext(ctx).Model(&GroupRecord{}).Select("id", "name").Order("name").Scan(&groups).Error; err != nil {
		return nil, fmt.Errorf("list group names: %w", err)
	}

	return groups, nil
}

// GetGroup returns ErrGroupNotFound if id doesn't exist.
func (s *Store) GetGroup(ctx context.Context, id uuid.UUID) (GroupRecord, error) {
	var g GroupRecord

	err := s.db.WithContext(ctx).Where("id = ?", id).Take(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return GroupRecord{}, ErrGroupNotFound
	}

	if err != nil {
		return GroupRecord{}, fmt.Errorf("get group: %w", err)
	}

	return g, nil
}

// CreateGroup returns ErrGroupExists if name is taken.
func (s *Store) CreateGroup(ctx context.Context, name string, perms Permissions, oidcGroupClaim, actor string) (GroupRecord, error) {
	g := GroupRecord{
		ID:                  uuid.Must(uuid.NewV7()),
		Name:                name,
		CanCreate:           perms.CanCreate,
		CanEdit:             perms.CanEdit,
		CanDelete:           perms.CanDelete,
		CanEditGeoObjects:   perms.CanEditGeoObjects,
		CanDeleteGeoObjects: perms.CanDeleteGeoObjects,
		CanViewAll:          perms.CanViewAll,
		CanViewAllVersions:  perms.CanViewAllVersions,
		IsAdmin:             perms.IsAdmin,
		OIDCGroupClaim:      oidcGroupClaim,
		CreatedBy:           actor,
		UpdatedBy:           actor,
	}

	if err := s.db.WithContext(ctx).Create(&g).Error; err != nil {
		if isPgErrCode(err, "23505") {
			return GroupRecord{}, ErrGroupExists
		}

		return GroupRecord{}, fmt.Errorf("create group: %w", err)
	}

	return g, nil
}

// UpdateGroup returns ErrGroupNotFound or ErrGroupExists. It clears every
// cached permission, since a group's members can't be cheaply enumerated.
func (s *Store) UpdateGroup(ctx context.Context, id uuid.UUID, name string, perms Permissions, oidcGroupClaim, actor string) (GroupRecord, error) {
	res := s.db.WithContext(ctx).Model(&GroupRecord{}).Where("id = ?", id).Updates(map[string]any{
		colName:                  name,
		"can_create":             perms.CanCreate,
		"can_edit":               perms.CanEdit,
		"can_delete":             perms.CanDelete,
		"can_edit_geo_objects":   perms.CanEditGeoObjects,
		"can_delete_geo_objects": perms.CanDeleteGeoObjects,
		"can_view_all":           perms.CanViewAll,
		"can_view_all_versions":  perms.CanViewAllVersions,
		"is_admin":               perms.IsAdmin,
		"oidc_group_claim":       oidcGroupClaim,
		colUpdatedBy:             actor,
		colUpdatedAt:             gorm.Expr("now()"),
	})
	if res.Error != nil {
		if isPgErrCode(res.Error, "23505") {
			return GroupRecord{}, ErrGroupExists
		}

		return GroupRecord{}, fmt.Errorf("update group: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return GroupRecord{}, ErrGroupNotFound
	}

	var g GroupRecord
	if err := s.db.WithContext(ctx).Where("id = ?", id).Take(&g).Error; err != nil {
		return GroupRecord{}, fmt.Errorf("update group: %w", err)
	}

	s.permsCache.clear()
	s.mapPermCache.clear()

	return g, nil
}

// DeleteGroup returns ErrGroupNotFound if id doesn't exist.
func (s *Store) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("id = ?", id).Delete(&GroupRecord{})
	if res.Error != nil {
		return fmt.Errorf("delete group: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrGroupNotFound
	}

	s.permsCache.clear()
	s.mapPermCache.clear()

	return nil
}
