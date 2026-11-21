package store

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// errRollback ends a test transaction, so its fixtures and deletions never
// reach the shared database.
var errRollback = errors.New("rollback")

// localUsersFixture is created inside the test transaction, so a Migrate run
// by another test binary can't see or delete it. Its admins predate every
// committed account, so the older one is the heir.
type localUsersFixture struct {
	owner, tokenHolder string
	ownedMap           uuid.UUID
	oldAdmin, newAdmin int64
}

func createLocalUsersFixture(t *testing.T, tx *gorm.DB) localUsersFixture {
	t.Helper()

	sfx := uuid.NewString()[:8]
	now := time.Now()
	f := localUsersFixture{owner: "local-owner-" + sfx, tokenHolder: "local-holder-" + sfx, ownedMap: uuid.New()}

	insert := func(username, subject string, createdAt time.Time, isAdmin bool) int64 {
		u := UserRecord{Username: username, OIDCSubject: subject, CreatedAt: createdAt, IsAdmin: isAdmin}
		if subject != "" {
			u.OIDCIssuer = "https://idp.example.com"
		}

		if err := tx.Create(&u).Error; err != nil {
			t.Fatalf("insert user %q: %v", username, err)
		}

		return u.ID
	}

	ownerID := insert(f.owner, "", now, true)
	insert(f.tokenHolder, "", now, false)

	epoch := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	f.oldAdmin = insert("old-admin-"+sfx, "old-"+sfx, epoch, true)
	f.newAdmin = insert("new-admin-"+sfx, "new-"+sfx, epoch.Add(time.Hour), true)

	stmts := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO maps (uuid, name, owner_id, created_by, updated_by) VALUES (?, 'm', ?, 'x', 'x')`, []any{f.ownedMap, ownerID}},
		{`INSERT INTO api_tokens (id, username, token_hash) VALUES (?, ?, ?)`, []any{uuid.New(), f.tokenHolder, "hash-" + sfx}},
	}
	for _, stmt := range stmts {
		if err := tx.Exec(stmt.sql, stmt.args...).Error; err != nil {
			t.Fatalf("exec %q: %v", stmt.sql, err)
		}
	}

	return f
}

func usernameExists(t *testing.T, tx *gorm.DB, username string) bool {
	t.Helper()

	var n int64
	if err := tx.Model(&UserRecord{}).Where("username = ?", username).Count(&n).Error; err != nil {
		t.Fatalf("count user %q: %v", username, err)
	}

	return n > 0
}

//nolint:paralleltest // the no-admin case demotes every admin until its rollback, which would block other tests
func TestDeleteLocalUsers(t *testing.T) {
	s := newTestStore(t)

	if err := s.EnsureSyncUser(t.Context()); err != nil {
		t.Fatalf("EnsureSyncUser: %v", err)
	}

	tests := []struct {
		name          string
		noAdmin       bool
		wantOwnerGone bool
	}{
		{name: "maps go to the oldest OIDC admin", wantOwnerGone: true},
		{name: "map owners stay without an OIDC admin", noAdmin: true, wantOwnerGone: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.db.WithContext(t.Context()).Transaction(func(tx *gorm.DB) error {
				f := createLocalUsersFixture(t, tx)

				if tt.noAdmin {
					if err := tx.Exec(`UPDATE users SET is_admin = false WHERE is_admin`).Error; err != nil {
						t.Fatalf("demote admins: %v", err)
					}
				}

				if err := deleteLocalUsers(tx); err != nil {
					t.Fatalf("deleteLocalUsers: %v", err)
				}

				assertLocalUsersDeleted(t, tx, f, tt.wantOwnerGone)

				return errRollback
			})
			if !errors.Is(err, errRollback) {
				t.Fatalf("transaction: %v", err)
			}
		})
	}
}

func assertLocalUsersDeleted(t *testing.T, tx *gorm.DB, f localUsersFixture, wantOwnerGone bool) {
	t.Helper()

	if usernameExists(t, tx, f.tokenHolder) {
		t.Error("local account without maps survived")
	}

	if !usernameExists(t, tx, SyncUsername) {
		t.Error("sync account was deleted")
	}

	if gone := !usernameExists(t, tx, f.owner); gone != wantOwnerGone {
		t.Errorf("local map owner deleted = %v, want %v", gone, wantOwnerGone)
	}

	var ownerIDs []int64
	if err := tx.Model(&MapRecord{}).Where("uuid = ?", f.ownedMap).Pluck("owner_id", &ownerIDs).Error; err != nil {
		t.Fatalf("load map owner: %v", err)
	}

	if wantOwnerGone && (len(ownerIDs) != 1 || ownerIDs[0] != f.oldAdmin) {
		t.Errorf("map owner ids = %v, want the oldest OIDC admin %d", ownerIDs, f.oldAdmin)
	}

	var tokens int64
	if err := tx.Model(&APITokenRecord{}).Where("username = ?", f.tokenHolder).Count(&tokens).Error; err != nil {
		t.Fatalf("count api tokens: %v", err)
	}

	if tokens != 0 {
		t.Errorf("%d api tokens outlived their local account", tokens)
	}
}
