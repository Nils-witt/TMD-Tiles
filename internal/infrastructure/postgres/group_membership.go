package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// SyncGroupMembershipByOIDCClaims sets username's groups to exactly those
// linked to claimValues, creating groups for unknown values. It runs on every
// OIDC login, since membership is only ever managed by the IdP. A change of
// membership, and of admin status with it, is logged and audited.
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

	before, err := s.GetPermissions(ctx, username)
	if err != nil {
		return fmt.Errorf("sync group membership: %w", err)
	}

	added, removed, err := s.replaceGroupMembership(ctx, username, ids)
	if err != nil {
		return err
	}

	if len(added) == 0 && len(removed) == 0 {
		return nil
	}

	slog.InfoContext(ctx, "synced oidc group membership", "user", username, "added_groups", added, "removed_groups", removed)
	s.recordAccountChange(ctx, oidcSyncActor, "sync_groups", username, fmt.Sprintf("added=%q removed=%q", added, removed))

	after, err := s.GetPermissions(ctx, username)
	if err != nil {
		return fmt.Errorf("sync group membership: %w", err)
	}

	s.recordAdminChange(ctx, username, before.IsAdmin, after.IsAdmin)

	return nil
}

// recordAdminChange logs and audits username gaining or losing admin through
// IdP groups.
func (s *Store) recordAdminChange(ctx context.Context, username string, wasAdmin, isAdmin bool) {
	switch {
	case isAdmin && !wasAdmin:
		slog.WarnContext(ctx, "oidc group membership granted admin", "user", username)
		s.recordAccountChange(ctx, oidcSyncActor, "grant_admin", username, "via oidc groups")
	case wasAdmin && !isAdmin:
		slog.InfoContext(ctx, "oidc group membership revoked admin", "user", username)
		s.recordAccountChange(ctx, oidcSyncActor, "revoke_admin", username, "via oidc groups")
	}
}

// replaceGroupMembership runs after groups are resolved, so a name-collision
// retry in getOrCreateGroupByOIDCClaim never has to unwind this transaction.
// It returns the names of the groups username joined and left.
func (s *Store) replaceGroupMembership(ctx context.Context, username string, ids []uuid.UUID) (added, removed []string, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		oldIDs, err := queryColumn[uuid.UUID](ctx, tx, `SELECT group_id FROM group_members WHERE username = $1`, username)
		if err != nil {
			return fmt.Errorf("sync group membership: load existing: %w", err)
		}

		addedIDs, removedIDs := diffIDs(oldIDs, ids)
		if added, err = groupNames(ctx, tx, addedIDs); err != nil {
			return err
		}

		if removed, err = groupNames(ctx, tx, removedIDs); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `DELETE FROM group_members WHERE username = $1`, username); err != nil {
			return fmt.Errorf("sync group membership: clear existing: %w", err)
		}

		for _, id := range ids {
			if _, err := tx.Exec(ctx, `INSERT INTO group_members (group_id, username) VALUES ($1, $2)`, id, username); err != nil {
				return fmt.Errorf("sync group membership: insert: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	s.permsCache.invalidate(username)
	// Which maps the groups grant isn't known here, so drop every per-map entry
	// of username.
	s.mapPermCache.invalidateWhere(func(k mapPermKey) bool { return k.username == username })

	return added, removed, nil
}

// diffIDs returns the ids in next but not prev, and those in prev but not next.
func diffIDs(prev, next []uuid.UUID) (added, removed []uuid.UUID) {
	for _, id := range next {
		if !slices.Contains(prev, id) {
			added = append(added, id)
		}
	}

	for _, id := range prev {
		if !slices.Contains(next, id) {
			removed = append(removed, id)
		}
	}

	return added, removed
}

// groupNames returns the sorted names of the groups ids.
func groupNames(ctx context.Context, q querier, ids []uuid.UUID) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	names, err := queryColumn[string](ctx, q, `SELECT name FROM groups WHERE id = ANY($1) ORDER BY name`, ids)
	if err != nil {
		return nil, fmt.Errorf("sync group membership: load group names: %w", err)
	}

	return names, nil
}

// IsGroupMember is uncached: it's only used to decide who to notify of a
// group's permission change.
func (s *Store) IsGroupMember(ctx context.Context, groupID uuid.UUID, username string) (bool, error) {
	var isMember bool

	err := s.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM group_members WHERE group_id = $1 AND username = $2)
	`, groupID, username).Scan(&isMember)
	if err != nil {
		return false, fmt.Errorf("check group membership: %w", err)
	}

	return isMember, nil
}

// getOrCreateGroupByOIDCClaim creates a group granting nothing the first time a
// login names an unknown IdP group, like CreateOIDCUser: an admin opts it into
// capabilities later. "oidc-sync" as its author marks it as auto-created.
func (s *Store) getOrCreateGroupByOIDCClaim(ctx context.Context, claimValue string) (uuid.UUID, error) {
	id, err := s.findGroupByOIDCClaim(ctx, claimValue)
	if err == nil {
		return id, nil
	}

	if !errors.Is(err, domain.ErrGroupNotFound) {
		return uuid.UUID{}, err
	}

	id, err = s.insertOIDCGroup(ctx, claimValue, claimValue)
	if err == nil {
		return id, nil
	}

	if !isPgErrCode(err, "23505") {
		return uuid.UUID{}, fmt.Errorf("create group: %w", err)
	}

	// A unique violation means either a concurrent sync linked claimValue
	// first, or the name is taken by another group, which a random suffix
	// resolves.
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

func (s *Store) findGroupByOIDCClaim(ctx context.Context, claimValue string) (uuid.UUID, error) {
	var id uuid.UUID

	err := s.db.QueryRow(ctx, `SELECT id FROM groups WHERE oidc_group_claim = $1`, claimValue).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.UUID{}, domain.ErrGroupNotFound
	}

	if err != nil {
		return uuid.UUID{}, fmt.Errorf("look up group by oidc_group_claim: %w", err)
	}

	return id, nil
}

func (s *Store) insertOIDCGroup(ctx context.Context, claimValue, name string) (uuid.UUID, error) {
	const actor = "oidc-sync"

	g, err := insertGroup(ctx, s.db, domain.GroupRecord{
		ID:             uuid.Must(uuid.NewV7()),
		Name:           name,
		OIDCGroupClaim: claimValue,
		CreatedBy:      actor,
		UpdatedBy:      actor,
	})
	if err != nil {
		return uuid.UUID{}, err
	}

	return g.ID, nil
}

// EnsureOIDCAdminGroup makes the group linked to claimValue grant admin,
// creating it if needed. Since membership is re-synced from the claim on every
// login, admin then follows the IdP. It runs on every startup, so the
// configuration wins over the UI. It reports whether anything changed.
func (s *Store) EnsureOIDCAdminGroup(ctx context.Context, claimValue string) (changed bool, err error) {
	id, err := s.getOrCreateGroupByOIDCClaim(ctx, claimValue)
	if err != nil {
		return false, fmt.Errorf("ensure oidc admin group: %w", err)
	}

	tag, err := s.db.Exec(ctx, `
		UPDATE groups SET is_admin = true, updated_by = $2, updated_at = now() WHERE id = $1 AND NOT is_admin
	`, id, oidcSyncActor)
	if err != nil {
		return false, fmt.Errorf("ensure oidc admin group: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return false, nil
	}

	// The group's members aren't cheaply enumerable, as in UpdateGroup.
	s.permsCache.clear()
	s.mapPermCache.clear()

	return true, nil
}
