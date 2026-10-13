package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// groupMemberModel is the GORM-mapped form of one row in group_members —
// there's no public record type for it since membership is never read back
// as a standalone entity (see GetPermissions/GetMapPermission's joins
// instead).
type groupMemberModel struct {
	GroupID  uuid.UUID `gorm:"column:group_id;type:uuid;primaryKey"`
	Username string    `gorm:"column:username;primaryKey"`
	SyncedAt time.Time `gorm:"column:synced_at;not null;default:now()"`
}

func (groupMemberModel) TableName() string { return "group_members" }

// SyncGroupMembershipByOIDCClaims replaces username's group memberships
// with exactly the groups whose oidc_group_claim appears in claimValues (the
// ID token's "groups" claim; deduplicated, blanks skipped), auto-creating a
// group for any value that doesn't match one yet (see
// getOrCreateGroupByOIDCClaim). Called on every successful OIDC login (see
// the auth/oidc package) since a user's IdP group membership can change
// between logins and must stay in sync — group membership is never
// locally/manually managed.
func (s *Store) SyncGroupMembershipByOIDCClaims(ctx context.Context, username string, claimValues []string) error {
	ids := make([]uuid.UUID, 0, len(claimValues))
	seen := make(map[string]bool, len(claimValues))

	for _, v := range claimValues {
		if v == "" || seen[v] {
			continue
		}

		seen[v] = true

		id, err := s.getOrCreateGroupByOIDCClaim(ctx, v)
		if err != nil {
			return fmt.Errorf("sync group membership: resolve group for oidc_group_claim=%q: %w", v, err)
		}

		ids = append(ids, id)
	}

	return s.replaceGroupMembership(ctx, username, ids)
}

// replaceGroupMembership fully replaces username's group_members rows with
// ids. ids may be empty — a user with no IdP groups ends up in no groups at
// all, since this is a full resync, not an incremental add. Group
// resolution/creation happens before this replacing transaction (rather
// than inside it) so a name-collision retry (see
// getOrCreateGroupByOIDCClaim) never has to unwind a partially-aborted
// transaction.
func (s *Store) replaceGroupMembership(ctx context.Context, username string, ids []uuid.UUID) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("username = ?", username).Delete(&groupMemberModel{}).Error; err != nil {
			return fmt.Errorf("sync group membership: clear existing: %w", err)
		}

		for _, id := range ids {
			if err := tx.Create(&groupMemberModel{GroupID: id, Username: username}).Error; err != nil {
				return fmt.Errorf("sync group membership: insert: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	s.permsCache.invalidate(username)
	// Which maps the old or new groups grant access to isn't known here, so
	// drop every per-map entry for username rather than leaving a group
	// they just left granting its per-map access until the entry expires.
	s.mapPermCache.invalidateWhere(func(k mapPermKey) bool { return k.username == username })

	return nil
}

// IsGroupMember reports whether username currently belongs to group groupID.
// Uncached: it's only consulted when deciding who to notify of a group's
// permission change, which is rare.
func (s *Store) IsGroupMember(ctx context.Context, groupID uuid.UUID, username string) (bool, error) {
	var count int64

	err := s.db.WithContext(ctx).Model(&groupMemberModel{}).
		Where("group_id = ? AND username = ?", groupID, username).
		Count(&count).Error
	if err != nil {
		return false, fmt.Errorf("check group membership: %w", err)
	}

	return count > 0, nil
}

// getOrCreateGroupByOIDCClaim resolves the group linked to claimValue via
// oidc_group_claim, auto-creating one — named claimValue, with every
// permission flag false and no per-map grants — the first time a login
// references an IdP group this server hasn't seen before. This mirrors
// CreateOIDCUser's "least privilege; an admin grants whatever access is
// appropriate afterward" precedent: the group exists and its members are
// tracked, but it grants nothing until an admin opts it into some
// capability via PUT /groups/{id}. "oidc-sync" is recorded in
// created_by/updated_by so an admin can tell an auto-created group apart
// from one they made themselves — not a real username, same as
// audit_logs.actor isn't constrained to be one.
func (s *Store) getOrCreateGroupByOIDCClaim(ctx context.Context, claimValue string) (uuid.UUID, error) {
	id, err := s.findGroupByOIDCClaim(ctx, claimValue)
	if err == nil {
		return id, nil
	}

	if !errors.Is(err, ErrGroupNotFound) {
		return uuid.UUID{}, err
	}

	id, err = s.insertOIDCGroup(ctx, claimValue, claimValue)
	if err == nil {
		return id, nil
	}

	if !isPgErrCode(err, "23505") {
		return uuid.UUID{}, fmt.Errorf("create group: %w", err)
	}

	// Unique violation on the insert above is ambiguous: either a
	// concurrent sync just linked claimValue first (recheck and use it), or
	// the name collides with some other, differently-linked group's
	// existing name (retry once with a random suffix, same disambiguation
	// CreateOIDCUser uses for a colliding username).
	if id, err := s.findGroupByOIDCClaim(ctx, claimValue); err == nil {
		return id, nil
	}

	suffix, err := randomUsernameSuffix()
	if err != nil {
		return uuid.UUID{}, err
	}

	id, err = s.insertOIDCGroup(ctx, claimValue, claimValue+"-"+suffix)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("create group: %w", err)
	}

	return id, nil
}

// findGroupByOIDCClaim returns the id of the group linked to claimValue, or
// ErrGroupNotFound if none is.
func (s *Store) findGroupByOIDCClaim(ctx context.Context, claimValue string) (uuid.UUID, error) {
	var id uuid.UUID

	err := s.db.WithContext(ctx).Raw(`SELECT id FROM groups WHERE oidc_group_claim = ?`, claimValue).Row().Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.UUID{}, ErrGroupNotFound
	}

	if err != nil {
		return uuid.UUID{}, fmt.Errorf("look up group by oidc_group_claim: %w", err)
	}

	return id, nil
}

// insertOIDCGroup creates a new, all-permissions-false group named name,
// linked to claimValue.
func (s *Store) insertOIDCGroup(ctx context.Context, claimValue, name string) (uuid.UUID, error) {
	const actor = "oidc-sync"

	g := GroupRecord{
		ID:             uuid.Must(uuid.NewV7()),
		Name:           name,
		OIDCGroupClaim: claimValue,
		CreatedBy:      actor,
		UpdatedBy:      actor,
	}

	if err := s.db.WithContext(ctx).Create(&g).Error; err != nil {
		return uuid.UUID{}, err
	}

	return g.ID, nil
}

// EnsureOIDCAdminGroup makes the group linked to the OIDC groups-claim value
// claimValue grant admin, creating it (see getOrCreateGroupByOIDCClaim) if
// no login has referenced it yet. Admin then follows the IdP: membership is
// fully re-synced from the claim on every login, so whoever the IdP adds to
// or removes from that group gains or loses admin at their next login,
// with no per-user flag to clean up.
//
// It runs on every startup, so an admin who unticks is_admin on this group
// in the UI gets it back at the next restart: the configuration wins. It
// reports whether anything changed, for the caller to log.
func (s *Store) EnsureOIDCAdminGroup(ctx context.Context, claimValue string) (changed bool, err error) {
	id, err := s.getOrCreateGroupByOIDCClaim(ctx, claimValue)
	if err != nil {
		return false, fmt.Errorf("ensure oidc admin group: %w", err)
	}

	res := s.db.WithContext(ctx).Model(&GroupRecord{}).Where("id = ? AND NOT is_admin", id).Updates(map[string]any{
		"is_admin":   true,
		colUpdatedBy: "oidc-sync",
		colUpdatedAt: gorm.Expr("now()"),
	})
	if res.Error != nil {
		return false, fmt.Errorf("ensure oidc admin group: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return false, nil
	}

	// Same reasoning as UpdateGroup: the group's members aren't cheaply
	// enumerable here, so drop every cached permission entry.
	s.permsCache.clear()
	s.mapPermCache.clear()

	return true, nil
}
