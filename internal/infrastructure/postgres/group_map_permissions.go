package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// ListGroupMapPermissions returns mapID's group grants, oldest first.
func (s *Store) ListGroupMapPermissions(ctx context.Context, mapID uuid.UUID) ([]domain.GroupMapPermissionRecord, error) {
	perms, err := queryAll[domain.GroupMapPermissionRecord](ctx, s.db, `
		SELECT group_id, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
			can_view_all_versions, granted_at, granted_by
		FROM group_map_permissions WHERE map_uuid = $1 ORDER BY granted_at ASC
	`, mapID)
	if err != nil {
		return nil, fmt.Errorf("list group map permissions: %w", err)
	}

	return perms, nil
}

// SetGroupMapPermission creates or replaces groupID's grant on mapID, returning
// ErrMapPermissionInvalid for an unknown map or group. It clears the whole
// per-map permission cache, as UpdateGroup does.
func (s *Store) SetGroupMapPermission(ctx context.Context, mapID, groupID uuid.UUID, mp domain.MapPermission, grantedBy string) (domain.GroupMapPermissionRecord, error) {
	var grantedAt time.Time

	err := s.db.QueryRow(ctx, `
		INSERT INTO group_map_permissions (map_uuid, group_id, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions, granted_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (map_uuid, group_id)
		DO UPDATE SET can_view = EXCLUDED.can_view, can_edit = EXCLUDED.can_edit, can_delete = EXCLUDED.can_delete,
			can_edit_geo_objects = EXCLUDED.can_edit_geo_objects, can_delete_geo_objects = EXCLUDED.can_delete_geo_objects,
			can_view_all_versions = EXCLUDED.can_view_all_versions, granted_by = EXCLUDED.granted_by, granted_at = now()
		RETURNING granted_at
	`, mapID, groupID, mp.CanView, mp.CanEdit, mp.CanDelete, mp.CanEditGeoObjects, mp.CanDeleteGeoObjects, mp.CanViewAllVersions, grantedBy).
		Scan(&grantedAt)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return domain.GroupMapPermissionRecord{}, domain.ErrMapPermissionInvalid
		}

		return domain.GroupMapPermissionRecord{}, fmt.Errorf("set group map permission: %w", err)
	}

	s.mapPermCache.clear()

	return domain.GroupMapPermissionRecord{
		GroupID:             groupID,
		CanView:             mp.CanView,
		CanEdit:             mp.CanEdit,
		CanDelete:           mp.CanDelete,
		CanEditGeoObjects:   mp.CanEditGeoObjects,
		CanDeleteGeoObjects: mp.CanDeleteGeoObjects,
		CanViewAllVersions:  mp.CanViewAllVersions,
		GrantedAt:           grantedAt,
		GrantedBy:           grantedBy,
	}, nil
}

// DeleteGroupMapPermission revokes groupID's grant on mapID, if any.
func (s *Store) DeleteGroupMapPermission(ctx context.Context, mapID, groupID uuid.UUID) error {
	_, err := s.db.Exec(ctx, `DELETE FROM group_map_permissions WHERE map_uuid = $1 AND group_id = $2`, mapID, groupID)
	if err != nil {
		return fmt.Errorf("delete group map permission: %w", err)
	}

	s.mapPermCache.clear()

	return nil
}
