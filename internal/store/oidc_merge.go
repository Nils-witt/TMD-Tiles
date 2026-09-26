package store

import (
	"fmt"
	"log"

	"gorm.io/gorm"
)

// mergeDuplicateOIDCSubjects folds every set of accounts linked to the same
// OIDC subject into the oldest one of the set, so the unique index on
// users.oidc_subject (see secondaryIndexes) can be built. Such duplicates
// date from before accounts were keyed by subject alone, when the same
// subject arriving via two issuers got two accounts. Everything
// referencing a duplicate is moved to the surviving account, which ends up
// with the union of both accounts' permissions:
//
//   - owned maps (maps.owner_id) and API keys are reassigned;
//   - refresh tokens are reassigned, so existing sessions keep working;
//   - per-map grants are merged, OR-ing each permission flag where both
//     accounts had a grant on the same map;
//   - group memberships are merged (the next login's group sync then
//     settles them against the provider's groups claim);
//   - global permission flags (including is_admin) are OR-ed;
//   - a linked LDAP DN is carried over if the survivor has none.
//
// Free-text attribution columns (created_by, updated_by, granted_by, audit
// log actors) are history and are left as they were. It all runs in one
// transaction, and is a no-op when there are no duplicates.
func mergeDuplicateOIDCSubjects(db *gorm.DB) error {
	var users []UserRecord

	err := db.Raw(`SELECT * FROM users WHERE oidc_subject IN (
		SELECT oidc_subject FROM users WHERE oidc_subject <> '' GROUP BY oidc_subject HAVING count(*) > 1
	) ORDER BY oidc_subject, created_at, id`).Scan(&users).Error
	if err != nil {
		return fmt.Errorf("find duplicate oidc accounts: %w", err)
	}

	if len(users) == 0 {
		return nil
	}

	return db.Transaction(func(tx *gorm.DB) error {
		var keep UserRecord

		for _, u := range users {
			if u.OIDCSubject != keep.OIDCSubject {
				keep = u
				continue
			}

			if err := mergeUserInto(tx, u, keep); err != nil {
				return fmt.Errorf("merge oidc account %q into %q: %w", u.Username, keep.Username, err)
			}

			log.Printf("store: merged account %q into %q (same oidc subject)", u.Username, keep.Username)
		}

		return nil
	})
}

// mergeUserInto moves everything referencing dup over to keep, then deletes
// dup. See mergeDuplicateOIDCSubjects for exactly what is merged and how.
func mergeUserInto(tx *gorm.DB, dup, keep UserRecord) error {
	stmts := []struct {
		sql  string
		args []any
	}{
		{`UPDATE maps SET owner_id = ? WHERE owner_id = ?`, []any{keep.ID, dup.ID}},
		{`UPDATE api_keys SET username = ? WHERE username = ?`, []any{keep.Username, dup.Username}},
		{`UPDATE refresh_tokens SET username = ? WHERE username = ?`, []any{keep.Username, dup.Username}},
		{
			`INSERT INTO map_permissions (map_uuid, username, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions, granted_at, granted_by)
			SELECT map_uuid, ?, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions, granted_at, granted_by
			FROM map_permissions WHERE username = ?
			ON CONFLICT (map_uuid, username) DO UPDATE SET
				can_view = map_permissions.can_view OR EXCLUDED.can_view,
				can_edit = map_permissions.can_edit OR EXCLUDED.can_edit,
				can_delete = map_permissions.can_delete OR EXCLUDED.can_delete,
				can_edit_geo_objects = map_permissions.can_edit_geo_objects OR EXCLUDED.can_edit_geo_objects,
				can_delete_geo_objects = map_permissions.can_delete_geo_objects OR EXCLUDED.can_delete_geo_objects,
				can_view_all_versions = map_permissions.can_view_all_versions OR EXCLUDED.can_view_all_versions`,
			[]any{keep.Username, dup.Username},
		},
		{
			`INSERT INTO group_members (group_id, username, synced_at)
			SELECT group_id, ?, synced_at FROM group_members WHERE username = ?
			ON CONFLICT (group_id, username) DO NOTHING`,
			[]any{keep.Username, dup.Username},
		},
		// Deleting dup cascades away its now-copied map_permissions and
		// group_members rows, and frees its ldap_dn for keep below.
		{`DELETE FROM users WHERE id = ?`, []any{dup.ID}},
		{
			`UPDATE users SET
				can_create = can_create OR ?,
				can_edit = can_edit OR ?,
				can_delete = can_delete OR ?,
				can_edit_geo_objects = can_edit_geo_objects OR ?,
				can_delete_geo_objects = can_delete_geo_objects OR ?,
				can_view_all = can_view_all OR ?,
				can_view_all_versions = can_view_all_versions OR ?,
				is_admin = is_admin OR ?,
				ldap_dn = CASE WHEN ldap_dn = '' THEN ? ELSE ldap_dn END
			WHERE id = ?`,
			[]any{dup.CanCreate, dup.CanEdit, dup.CanDelete, dup.CanEditGeoObjects, dup.CanDeleteGeoObjects, dup.CanViewAll, dup.CanViewAllVersions, dup.IsAdmin, dup.LDAPDN, keep.ID},
		},
	}

	for _, stmt := range stmts {
		if err := tx.Exec(stmt.sql, stmt.args...).Error; err != nil {
			return err
		}
	}

	return nil
}
