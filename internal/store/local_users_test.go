package store

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// errRollback undoes a test transaction.
var errRollback = errors.New("rollback")

func mustCreateLocalUser(t *testing.T, s *Store) string {
	t.Helper()

	u := UserRecord{Username: uniqueName("local")}
	if err := s.db.WithContext(t.Context()).Create(&u).Error; err != nil {
		t.Fatalf("insert local user: %v", err)
	}

	return u.Username
}

func countUsers(t *testing.T, s *Store, usernames ...string) int64 {
	t.Helper()

	var n int64
	if err := s.db.WithContext(t.Context()).Model(&UserRecord{}).Where("username IN ?", usernames).Count(&n).Error; err != nil {
		t.Fatalf("count users: %v", err)
	}

	return n
}

//nolint:paralleltest // deletes every local account and, in a rolled-back transaction, every admin flag
func TestDeleteLocalUsers(t *testing.T) {
	s := newTestStore(t)
	owner := mustCreateLocalUser(t, s)
	signedIn := mustCreateLocalUser(t, s)
	admin := mustCreateUser(t, s, Permissions{IsAdmin: true})
	mapID := mustCreateMap(t, s, owner)
	session := mustCreateLoginSession(t, s, signedIn, "")

	if err := s.EnsureSyncUser(t.Context()); err != nil {
		t.Fatalf("EnsureSyncUser: %v", err)
	}

	t.Run("refuses to orphan maps without an OIDC admin", func(t *testing.T) {
		assertDeleteRefusedWithoutAdmin(t, s)

		if got := countUsers(t, s, owner, signedIn); got != 2 {
			t.Errorf("%d of 2 local accounts left, want both", got)
		}
	})

	if err := deleteLocalUsers(s.db.WithContext(t.Context())); err != nil {
		t.Fatalf("deleteLocalUsers: %v", err)
	}

	t.Run("deletes local accounts and what they hold", func(t *testing.T) {
		if got := countUsers(t, s, owner, signedIn); got != 0 {
			t.Errorf("%d local accounts left, want 0", got)
		}

		assertSessionActive(t, s, session.ID, false)

		if _, err := s.RotateRefreshToken(t.Context(), session.RefreshToken, testRefreshTTL); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Errorf("deleted account's refresh token: err = %v, want ErrInvalidRefreshToken", err)
		}
	})

	t.Run("keeps OIDC and sync accounts", func(t *testing.T) {
		if got := countUsers(t, s, admin, SyncUsername); got != 2 {
			t.Errorf("%d of the OIDC and sync accounts left, want both", got)
		}
	})

	t.Run("hands maps to an OIDC admin", func(t *testing.T) {
		assertOwnedByOIDCAdmin(t, s, mapID)
	})

	t.Run("does nothing once no local account is left", func(t *testing.T) {
		if err := deleteLocalUsers(s.db.WithContext(t.Context())); err != nil {
			t.Fatalf("deleteLocalUsers again: %v", err)
		}
	})
}

// assertDeleteRefusedWithoutAdmin clears every admin flag in a transaction it
// rolls back, so deleting local accounts that own maps has no heir.
func assertDeleteRefusedWithoutAdmin(t *testing.T, s *Store) {
	t.Helper()

	err := s.db.WithContext(t.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE users SET is_admin = false`).Error; err != nil {
			return err
		}

		if err := tx.Exec(`UPDATE groups SET is_admin = false`).Error; err != nil {
			return err
		}

		if _, err := deleteLocalUsersIn(tx); !errors.Is(err, errNoLocalMapsHeir) {
			t.Errorf("deleteLocalUsersIn() error = %v, want errNoLocalMapsHeir", err)
		}

		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("transaction: %v", err)
	}
}

func assertOwnedByOIDCAdmin(t *testing.T, s *Store, mapID uuid.UUID) {
	t.Helper()

	m, err := s.GetMap(t.Context(), mapID)
	if err != nil {
		t.Fatalf("GetMap: %v", err)
	}

	var subject string
	if err := s.db.WithContext(t.Context()).Raw(`SELECT oidc_subject FROM users WHERE username = ?`, m.Owner).Row().Scan(&subject); err != nil {
		t.Fatalf("look up new owner: %v", err)
	}

	perms, err := s.GetPermissions(t.Context(), m.Owner)
	if err != nil {
		t.Fatalf("GetPermissions: %v", err)
	}

	if subject == "" || !perms.IsAdmin {
		t.Errorf("new owner %q: oidc subject %q, admin %v; want an OIDC admin", m.Owner, subject, perms.IsAdmin)
	}
}
