package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	ID                  uuid.UUID `json:"id" db:"id"`
	Name                string    `json:"name" db:"name"`
	CanCreate           bool      `json:"canCreate" db:"can_create"`
	CanEdit             bool      `json:"canEdit" db:"can_edit"`
	CanDelete           bool      `json:"canDelete" db:"can_delete"`
	CanEditGeoObjects   bool      `json:"canEditGeoObjects" db:"can_edit_geo_objects"`
	CanDeleteGeoObjects bool      `json:"canDeleteGeoObjects" db:"can_delete_geo_objects"`
	CanViewAll          bool      `json:"canViewAll" db:"can_view_all"`
	CanViewAllVersions  bool      `json:"canViewAllVersions" db:"can_view_all_versions"`
	IsAdmin             bool      `json:"isAdmin" db:"is_admin"`
	OIDCGroupClaim      string    `json:"oidcGroupClaim" db:"oidc_group_claim"`
	CreatedAt           time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt           time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy           string    `json:"createdBy" db:"created_by"`
	UpdatedBy           string    `json:"updatedBy" db:"updated_by"`
}

const groupColumns = `id, name, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
	can_view_all, can_view_all_versions, is_admin, oidc_group_claim, created_at, updated_at, created_by, updated_by`

// insertGroup returns g as stored.
func insertGroup(ctx context.Context, q querier, g GroupRecord) (GroupRecord, error) {
	return queryOne[GroupRecord](ctx, q, `
		INSERT INTO groups (id, name, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
			can_view_all, can_view_all_versions, is_admin, oidc_group_claim, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING `+groupColumns,
		g.ID, g.Name, g.CanCreate, g.CanEdit, g.CanDelete, g.CanEditGeoObjects, g.CanDeleteGeoObjects,
		g.CanViewAll, g.CanViewAllVersions, g.IsAdmin, g.OIDCGroupClaim, g.CreatedBy, g.UpdatedBy)
}

// GroupFilter filters ListGroups; its zero value matches every group.
type GroupFilter struct {
	Search string // substring match against name, case-insensitive
}

// apply adds f's set filters to c.
func (f GroupFilter) apply(c *conds) {
	if f.Search != "" {
		c.add("name ILIKE " + c.arg("%"+f.Search+"%"))
	}
}

// ListGroups returns the groups matching filter, oldest first.
func (s *Store) ListGroups(ctx context.Context, filter GroupFilter) ([]GroupRecord, error) {
	var c conds

	filter.apply(&c)

	groups, err := queryAll[GroupRecord](ctx, s.db, `SELECT `+groupColumns+` FROM groups`+c.where()+` ORDER BY created_at ASC`, c.args...)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}

	return groups, nil
}

// GroupName is a group as the sharing dialog lists it, without what the group
// grants.
type GroupName struct {
	ID   uuid.UUID `json:"id" db:"id"`
	Name string    `json:"name" db:"name"`
}

// ListGroupNames returns every group's id and name, sorted by name.
func (s *Store) ListGroupNames(ctx context.Context) ([]GroupName, error) {
	groups, err := queryAll[GroupName](ctx, s.db, `SELECT id, name FROM groups ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list group names: %w", err)
	}

	return groups, nil
}

// GetGroup returns ErrGroupNotFound if id doesn't exist.
func (s *Store) GetGroup(ctx context.Context, id uuid.UUID) (GroupRecord, error) {
	g, err := queryOne[GroupRecord](ctx, s.db, `SELECT `+groupColumns+` FROM groups WHERE id = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return GroupRecord{}, ErrGroupNotFound
	}

	if err != nil {
		return GroupRecord{}, fmt.Errorf("get group: %w", err)
	}

	return g, nil
}

// CreateGroup returns ErrGroupExists if name is taken.
func (s *Store) CreateGroup(ctx context.Context, name string, perms Permissions, oidcGroupClaim, actor string) (GroupRecord, error) {
	g, err := insertGroup(ctx, s.db, GroupRecord{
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
	})
	if err != nil {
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
	g, err := queryOne[GroupRecord](ctx, s.db, `
		UPDATE groups SET name = $2, can_create = $3, can_edit = $4, can_delete = $5, can_edit_geo_objects = $6,
			can_delete_geo_objects = $7, can_view_all = $8, can_view_all_versions = $9, is_admin = $10,
			oidc_group_claim = $11, updated_by = $12, updated_at = now()
		WHERE id = $1
		RETURNING `+groupColumns,
		id, name, perms.CanCreate, perms.CanEdit, perms.CanDelete, perms.CanEditGeoObjects, perms.CanDeleteGeoObjects,
		perms.CanViewAll, perms.CanViewAllVersions, perms.IsAdmin, oidcGroupClaim, actor)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return GroupRecord{}, ErrGroupNotFound
		}

		if isPgErrCode(err, "23505") {
			return GroupRecord{}, ErrGroupExists
		}

		return GroupRecord{}, fmt.Errorf("update group: %w", err)
	}

	s.permsCache.clear()
	s.mapPermCache.clear()

	return g, nil
}

// DeleteGroup returns ErrGroupNotFound if id doesn't exist.
func (s *Store) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM groups WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete group: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrGroupNotFound
	}

	s.permsCache.clear()
	s.mapPermCache.clear()

	return nil
}
