package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

const groupColumns = `id, name, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
	can_view_all, can_view_all_versions, is_admin, oidc_group_claim, created_at, updated_at, created_by, updated_by`

// insertGroup returns g as stored.
func insertGroup(ctx context.Context, q querier, g domain.GroupRecord) (domain.GroupRecord, error) {
	return queryOne[domain.GroupRecord](ctx, q, `
		INSERT INTO groups (id, name, can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
			can_view_all, can_view_all_versions, is_admin, oidc_group_claim, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING `+groupColumns,
		g.ID, g.Name, g.CanCreate, g.CanEdit, g.CanDelete, g.CanEditGeoObjects, g.CanDeleteGeoObjects,
		g.CanViewAll, g.CanViewAllVersions, g.IsAdmin, g.OIDCGroupClaim, g.CreatedBy, g.UpdatedBy)
}

// addGroupFilter adds f's set filters to c.
func (c *conds) addGroupFilter(f domain.GroupFilter) {
	if f.Search != "" {
		c.add("name ILIKE " + c.arg("%"+f.Search+"%"))
	}
}

// ListGroups returns the groups matching filter, oldest first.
func (s *Store) ListGroups(ctx context.Context, filter domain.GroupFilter) ([]domain.GroupRecord, error) {
	var c conds

	c.addGroupFilter(filter)

	groups, err := queryAll[domain.GroupRecord](ctx, s.db, `SELECT `+groupColumns+` FROM groups`+c.where()+` ORDER BY created_at ASC`, c.args...)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}

	return groups, nil
}

// ListGroupNames returns every group's id and name, sorted by name.
func (s *Store) ListGroupNames(ctx context.Context) ([]domain.GroupName, error) {
	groups, err := queryAll[domain.GroupName](ctx, s.db, `SELECT id, name FROM groups ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list group names: %w", err)
	}

	return groups, nil
}

// GetGroup returns ErrGroupNotFound if id doesn't exist.
func (s *Store) GetGroup(ctx context.Context, id uuid.UUID) (domain.GroupRecord, error) {
	g, err := queryOne[domain.GroupRecord](ctx, s.db, `SELECT `+groupColumns+` FROM groups WHERE id = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.GroupRecord{}, domain.ErrGroupNotFound
	}

	if err != nil {
		return domain.GroupRecord{}, fmt.Errorf("get group: %w", err)
	}

	return g, nil
}

// CreateGroup returns ErrGroupExists if name is taken.
func (s *Store) CreateGroup(ctx context.Context, name string, perms domain.Permissions, oidcGroupClaim, actor string) (domain.GroupRecord, error) {
	g, err := insertGroup(ctx, s.db, domain.GroupRecord{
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
			return domain.GroupRecord{}, domain.ErrGroupExists
		}

		return domain.GroupRecord{}, fmt.Errorf("create group: %w", err)
	}

	return g, nil
}

// UpdateGroup returns ErrGroupNotFound or ErrGroupExists. It clears every
// cached permission, since a group's members can't be cheaply enumerated.
func (s *Store) UpdateGroup(ctx context.Context, id uuid.UUID, name string, perms domain.Permissions, oidcGroupClaim, actor string) (domain.GroupRecord, error) {
	g, err := queryOne[domain.GroupRecord](ctx, s.db, `
		UPDATE groups SET name = $2, can_create = $3, can_edit = $4, can_delete = $5, can_edit_geo_objects = $6,
			can_delete_geo_objects = $7, can_view_all = $8, can_view_all_versions = $9, is_admin = $10,
			oidc_group_claim = $11, updated_by = $12, updated_at = now()
		WHERE id = $1
		RETURNING `+groupColumns,
		id, name, perms.CanCreate, perms.CanEdit, perms.CanDelete, perms.CanEditGeoObjects, perms.CanDeleteGeoObjects,
		perms.CanViewAll, perms.CanViewAllVersions, perms.IsAdmin, oidcGroupClaim, actor)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.GroupRecord{}, domain.ErrGroupNotFound
		}

		if isPgErrCode(err, "23505") {
			return domain.GroupRecord{}, domain.ErrGroupExists
		}

		return domain.GroupRecord{}, fmt.Errorf("update group: %w", err)
	}

	s.permsCache.clear()
	s.mapPermCache.clear()

	return g, nil
}

// DeleteGroup returns the usernames of the group's former members, whose
// permissions the deletion changes, or ErrGroupNotFound if id doesn't exist.
// The members are read in the same transaction, since the cascade removes them.
func (s *Store) DeleteGroup(ctx context.Context, id uuid.UUID) (members []string, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		members, err = queryColumn[string](ctx, tx, `SELECT username FROM group_members WHERE group_id = $1 ORDER BY username`, id)
		if err != nil {
			return fmt.Errorf("delete group: load members: %w", err)
		}

		tag, err := tx.Exec(ctx, `DELETE FROM groups WHERE id = $1`, id)
		if err != nil {
			return fmt.Errorf("delete group: %w", err)
		}

		if tag.RowsAffected() == 0 {
			return domain.ErrGroupNotFound
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	s.permsCache.clear()
	s.mapPermCache.clear()

	return members, nil
}
