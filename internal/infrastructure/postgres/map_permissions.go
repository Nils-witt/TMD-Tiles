package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// GetMapPermission ORs username's grant on mapID with those of their groups, or
// returns the zero value. Results are cached, since this is on the tile-serving
// hot path.
func (s *Store) GetMapPermission(ctx context.Context, mapID uuid.UUID, username string) (domain.MapPermission, error) {
	key := mapPermKey{mapID: mapID, username: username}
	if mp, ok := s.mapPermCache.get(key); ok {
		return mp, nil
	}

	// An aggregate without GROUP BY always returns one row, all NULL when no
	// source has a grant. A nil *bool reads as false then, giving the zero
	// MapPermission.
	var canView, canEdit, canDelete, canEditGeo, canDeleteGeo, canViewAllVersions *bool

	err := s.db.QueryRow(ctx, `
		SELECT
			bool_or(can_view), bool_or(can_edit), bool_or(can_delete),
			bool_or(can_edit_geo_objects), bool_or(can_delete_geo_objects), bool_or(can_view_all_versions)
		FROM (
			SELECT can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions
			FROM map_permissions WHERE map_uuid = $1 AND username = $2
			UNION ALL
			SELECT gmp.can_view, gmp.can_edit, gmp.can_delete, gmp.can_edit_geo_objects, gmp.can_delete_geo_objects, gmp.can_view_all_versions
			FROM group_map_permissions gmp
			JOIN group_members gm ON gm.group_id = gmp.group_id
			WHERE gmp.map_uuid = $1 AND gm.username = $2
		) combined
	`, mapID, username).Scan(&canView, &canEdit, &canDelete, &canEditGeo, &canDeleteGeo, &canViewAllVersions)
	if err != nil {
		return domain.MapPermission{}, fmt.Errorf("get map permission: %w", err)
	}

	mp := domain.MapPermission{
		CanView:             isTrue(canView),
		CanEdit:             isTrue(canEdit),
		CanDelete:           isTrue(canDelete),
		CanEditGeoObjects:   isTrue(canEditGeo),
		CanDeleteGeoObjects: isTrue(canDeleteGeo),
		CanViewAllVersions:  isTrue(canViewAllVersions),
	}

	s.mapPermCache.set(key, mp)

	return mp, nil
}

// ListAllMapPermissions returns every per-map grant, oldest first.
func (s *Store) ListAllMapPermissions(ctx context.Context) ([]domain.MapPermissionEntry, error) {
	rows, err := s.db.Query(ctx, `
		SELECT
			m.uuid, m.name, m.description, m.current_version, m.visible_to_all, m.anonymous_allowed, m.created_at, m.updated_at, m.created_by, m.updated_by, owner_user.username,
			mp.username, mp.can_view, mp.can_edit, mp.can_delete, mp.can_edit_geo_objects, mp.can_delete_geo_objects, mp.can_view_all_versions, mp.granted_at, mp.granted_by
		FROM map_permissions mp
		JOIN maps m ON m.uuid = mp.map_uuid
		JOIN users owner_user ON owner_user.id = m.owner_id
		ORDER BY mp.granted_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list all map permissions: %w", err)
	}

	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.MapPermissionEntry, error) {
		var e domain.MapPermissionEntry

		err := row.Scan(
			&e.Map.UUID, &e.Map.Name, &e.Map.Description, &e.Map.CurrentVersion, &e.Map.VisibleToAll, &e.Map.AnonymousAllowed, &e.Map.CreatedAt, &e.Map.UpdatedAt, &e.Map.CreatedBy, &e.Map.UpdatedBy, &e.Map.Owner,
			&e.Permission.Username, &e.Permission.CanView, &e.Permission.CanEdit, &e.Permission.CanDelete, &e.Permission.CanEditGeoObjects, &e.Permission.CanDeleteGeoObjects, &e.Permission.CanViewAllVersions, &e.Permission.GrantedAt, &e.Permission.GrantedBy,
		)

		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("list all map permissions: %w", err)
	}

	return entries, nil
}

// ListMapPermissions returns mapID's per-user grants, oldest first.
func (s *Store) ListMapPermissions(ctx context.Context, mapID uuid.UUID) ([]domain.MapPermissionRecord, error) {
	perms, err := queryAll[domain.MapPermissionRecord](ctx, s.db, `
		SELECT username, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects,
			can_view_all_versions, granted_at, granted_by
		FROM map_permissions WHERE map_uuid = $1 ORDER BY granted_at ASC
	`, mapID)
	if err != nil {
		return nil, fmt.Errorf("list map permissions: %w", err)
	}

	return perms, nil
}

// SetMapPermission creates or replaces username's grant on mapID, returning
// ErrMapPermissionInvalid for an unknown map or user.
func (s *Store) SetMapPermission(ctx context.Context, mapID uuid.UUID, username string, mp domain.MapPermission, grantedBy string) (domain.MapPermissionRecord, error) {
	var grantedAt time.Time

	err := s.db.QueryRow(ctx, `
		INSERT INTO map_permissions (map_uuid, username, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions, granted_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (map_uuid, username)
		DO UPDATE SET can_view = EXCLUDED.can_view, can_edit = EXCLUDED.can_edit, can_delete = EXCLUDED.can_delete,
			can_edit_geo_objects = EXCLUDED.can_edit_geo_objects, can_delete_geo_objects = EXCLUDED.can_delete_geo_objects,
			can_view_all_versions = EXCLUDED.can_view_all_versions, granted_by = EXCLUDED.granted_by, granted_at = now()
		RETURNING granted_at
	`, mapID, username, mp.CanView, mp.CanEdit, mp.CanDelete, mp.CanEditGeoObjects, mp.CanDeleteGeoObjects, mp.CanViewAllVersions, grantedBy).
		Scan(&grantedAt)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return domain.MapPermissionRecord{}, domain.ErrMapPermissionInvalid
		}

		return domain.MapPermissionRecord{}, fmt.Errorf("set map permission: %w", err)
	}

	s.mapPermCache.invalidate(mapPermKey{mapID: mapID, username: username})

	return domain.MapPermissionRecord{
		Username:            username,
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

// DeleteMapPermission revokes username's grant on mapID, if any.
func (s *Store) DeleteMapPermission(ctx context.Context, mapID uuid.UUID, username string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM map_permissions WHERE map_uuid = $1 AND username = $2`, mapID, username)
	if err != nil {
		return fmt.Errorf("delete map permission: %w", err)
	}

	s.mapPermCache.invalidate(mapPermKey{mapID: mapID, username: username})

	return nil
}

// isTrue reads a nullable boolean, NULL as false.
func isTrue(b *bool) bool {
	return b != nil && *b
}
