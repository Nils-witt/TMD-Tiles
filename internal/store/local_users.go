package store

import (
	"fmt"
	"log/slog"

	"gorm.io/gorm"
)

// localUsersFilter matches the accounts left over from password login: no
// OIDC subject, so they can't sign in. The sync account is internal and stays.
const localUsersFilter = `oidc_subject = '' AND username <> ?`

// deleteLocalUsers removes every account left over from password login. Their
// maps go to the oldest OIDC admin first, since maps.owner_id doesn't cascade;
// everything else they hold (map permissions, group memberships, login
// sessions, API keys, API and MCP tokens) is deleted with them by the foreign
// keys. Without an OIDC admin, accounts that own maps are kept and logged, and
// the next startup tries again.
func deleteLocalUsers(db *gorm.DB) error {
	var usernames []string

	err := db.Transaction(func(tx *gorm.DB) error {
		heir, err := oldestOIDCAdminID(tx)
		if err != nil {
			return err
		}

		if heir != 0 {
			if err := tx.Exec(`UPDATE maps SET owner_id = ? WHERE owner_id IN (SELECT id FROM users WHERE `+localUsersFilter+`)`,
				heir, SyncUsername).Error; err != nil {
				return fmt.Errorf("transfer maps: %w", err)
			}
		}

		return tx.Raw(`DELETE FROM users WHERE `+localUsersFilter+` AND NOT EXISTS (SELECT 1 FROM maps WHERE maps.owner_id = users.id) RETURNING username`,
			SyncUsername).Scan(&usernames).Error
	})
	if err != nil {
		return fmt.Errorf("delete local users: %w", err)
	}

	if len(usernames) > 0 {
		slog.Info("deleted local accounts left over from password login", "count", len(usernames), "usernames", usernames)
	}

	return warnRemainingLocalUsers(db)
}

// oldestOIDCAdminID returns 0 when there is no OIDC admin.
func oldestOIDCAdminID(db *gorm.DB) (int64, error) {
	var ids []int64

	err := db.Model(&UserRecord{}).
		Where("is_admin AND oidc_subject <> ''").
		Order("created_at, id").
		Limit(1).
		Pluck("id", &ids).Error
	if err != nil {
		return 0, fmt.Errorf("find oldest oidc admin: %w", err)
	}

	if len(ids) == 0 {
		return 0, nil
	}

	return ids[0], nil
}

func warnRemainingLocalUsers(db *gorm.DB) error {
	var remaining []string

	if err := db.Model(&UserRecord{}).Where(localUsersFilter, SyncUsername).Order("username").
		Pluck("username", &remaining).Error; err != nil {
		return fmt.Errorf("list remaining local users: %w", err)
	}

	if len(remaining) > 0 {
		slog.Warn("kept local accounts that own maps because there is no oidc admin to take them over; sign in as an admin and restart",
			"count", len(remaining), "usernames", remaining)
	}

	return nil
}
