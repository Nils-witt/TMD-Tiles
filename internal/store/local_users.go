package store

import (
	"errors"
	"fmt"
	"log/slog"

	"gorm.io/gorm"
)

// localUsersCondition matches the accounts left over from password login:
// every account but the sync account has an OIDC subject now.
const localUsersCondition = `oidc_subject = '' AND username <> ?`

// errNoLocalMapsHeir stops startup rather than lose the maps of a local
// account nobody could take over.
var errNoLocalMapsHeir = errors.New("local accounts left over from password login own maps, but no OIDC admin exists to take them over; sign in once as an admin via OIDC (see -oidc-admin-group) and restart")

// deleteLocalUsers deletes the accounts left over from password login, which
// can't sign in any more. Their sessions, refresh tokens, API keys, MCP tokens,
// map grants and group memberships go with them by cascade. Their maps go to
// the oldest OIDC admin first, or, if there is none, it returns
// errNoLocalMapsHeir and deletes nothing.
//
// It does nothing once no local account is left.
func deleteLocalUsers(db *gorm.DB) error {
	var result localUsersDeletion

	err := db.Transaction(func(tx *gorm.DB) error {
		var err error

		result, err = deleteLocalUsersIn(tx)

		return err
	})
	if err != nil {
		return fmt.Errorf("delete local users: %w", err)
	}

	if len(result.usernames) > 0 {
		slog.Warn("deleted local accounts left over from password login",
			"usernames", result.usernames, "maps_reassigned", result.mapsReassigned, "heir", result.heir)
	}

	return nil
}

type localUsersDeletion struct {
	usernames      []string
	mapsReassigned int64
	heir           string
}

// deleteLocalUsersIn does deleteLocalUsers' work within tx.
func deleteLocalUsersIn(tx *gorm.DB) (localUsersDeletion, error) {
	var result localUsersDeletion

	var ownedMaps int64

	err := tx.Raw(`SELECT count(*) FROM maps WHERE owner_id IN (SELECT id FROM users WHERE `+localUsersCondition+`)`, SyncUsername).
		Row().Scan(&ownedMaps)
	if err != nil {
		return result, fmt.Errorf("count maps of local users: %w", err)
	}

	if ownedMaps > 0 {
		heirID, heir, err := localMapsHeir(tx)
		if err != nil {
			return result, err
		}

		res := tx.Exec(`UPDATE maps SET owner_id = ? WHERE owner_id IN (SELECT id FROM users WHERE `+localUsersCondition+`)`, heirID, SyncUsername)
		if res.Error != nil {
			return result, fmt.Errorf("reassign maps of local users: %w", res.Error)
		}

		result.mapsReassigned, result.heir = res.RowsAffected, heir
	}

	err = tx.Raw(`DELETE FROM users WHERE `+localUsersCondition+` RETURNING username`, SyncUsername).Scan(&result.usernames).Error
	if err != nil {
		return result, fmt.Errorf("delete local users: %w", err)
	}

	return result, nil
}

// localMapsHeir returns the oldest account with an OIDC subject that is an
// admin, by its own flag or a group's, or errNoLocalMapsHeir.
func localMapsHeir(tx *gorm.DB) (id int64, username string, err error) {
	var heirs []UserRecord

	err = tx.Raw(`
		SELECT u.id, u.username FROM users u
		WHERE u.oidc_subject <> '' AND (u.is_admin OR EXISTS (
			SELECT 1 FROM group_members gm JOIN groups g ON g.id = gm.group_id
			WHERE gm.username = u.username AND g.is_admin
		))
		ORDER BY u.created_at, u.id
		LIMIT 1
	`).Scan(&heirs).Error
	if err != nil {
		return 0, "", fmt.Errorf("find heir for maps of local users: %w", err)
	}

	if len(heirs) == 0 {
		return 0, "", errNoLocalMapsHeir
	}

	return heirs[0].ID, heirs[0].Username, nil
}
