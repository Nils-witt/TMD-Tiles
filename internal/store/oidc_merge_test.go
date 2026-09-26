package store

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// mustExec runs sql against st's database, failing the test on error.
func mustExec(t *testing.T, st *Store, sql string, args ...any) {
	t.Helper()

	if err := st.db.WithContext(t.Context()).Exec(sql, args...).Error; err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// insertTestUser inserts an OIDC-linked user created at createdAt, returning
// its id.
func insertTestUser(t *testing.T, st *Store, username, issuer, subject, ldapDN string, createdAt time.Time, canCreate, isAdmin bool) int64 {
	t.Helper()

	u := UserRecord{
		Username: username, PasswordHash: "x", OIDCIssuer: issuer, OIDCSubject: subject, LDAPDN: ldapDN,
		CreatedAt: createdAt, CanCreate: canCreate, IsAdmin: isAdmin,
	}
	if err := st.db.WithContext(t.Context()).Create(&u).Error; err != nil {
		t.Fatalf("insert user %q: %v", username, err)
	}

	return u.ID
}

//nolint:paralleltest // drops the unique oidc subject index for its setup, which must not overlap another test creating OIDC accounts
func TestMergeDuplicateOIDCSubjects(t *testing.T) {
	st := newTestStore(t)
	sfx := uuid.NewString()[:8]
	subject, other := "sub-"+sfx, "other-"+sfx
	keep, dup, alone := "keep-"+sfx, "dup-"+sfx, "alone-"+sfx

	// Recreate the pre-merge state: two accounts sharing a subject, which
	// the unique index would otherwise forbid.
	mustExec(t, st, `DROP INDEX `+oidcSubjectIndex)

	now := time.Now()
	keepID := insertTestUser(t, st, keep, "https://a.example.com", subject, "", now.Add(-time.Hour), true, false)
	dupID := insertTestUser(t, st, dup, "https://b.example.com", subject, "cn="+dup, now, false, true)
	insertTestUser(t, st, alone, "https://a.example.com", other, "", now, false, false)

	shared, dupOnly, dupMap := uuid.New(), uuid.New(), uuid.New()
	for _, m := range []struct {
		id    uuid.UUID
		owner int64
	}{{shared, keepID}, {dupOnly, keepID}, {dupMap, dupID}} {
		mustExec(t, st, `INSERT INTO maps (uuid, name, owner_id, created_by, updated_by) VALUES (?, 'm', ?, 'x', 'x')`, m.id, m.owner)
	}

	mustExec(t, st, `INSERT INTO map_permissions (map_uuid, username, can_view, granted_by) VALUES (?, ?, true, 'x')`, shared, keep)
	mustExec(t, st, `INSERT INTO map_permissions (map_uuid, username, can_edit, granted_by) VALUES (?, ?, true, 'x')`, shared, dup)
	mustExec(t, st, `INSERT INTO map_permissions (map_uuid, username, can_delete, granted_by) VALUES (?, ?, true, 'x')`, dupOnly, dup)

	g1, g2 := uuid.New(), uuid.New()
	mustExec(t, st, `INSERT INTO groups (id, name, created_by, updated_by) VALUES (?, ?, 'x', 'x'), (?, ?, 'x', 'x')`, g1, "g1-"+sfx, g2, "g2-"+sfx)
	mustExec(t, st, `INSERT INTO group_members (group_id, username) VALUES (?, ?), (?, ?), (?, ?)`, g1, keep, g1, dup, g2, dup)

	keyID := uuid.New()
	mustExec(t, st, `INSERT INTO api_keys (id, username, created_by) VALUES (?, ?, 'x')`, keyID, dup)
	mustExec(t, st, `INSERT INTO refresh_tokens (token_hash, username, expires_at) VALUES (?, ?, ?)`, "hash-"+sfx, dup, now.Add(time.Hour))

	if err := st.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var got UserRecord
	if err := st.db.WithContext(t.Context()).Where("username = ?", keep).First(&got).Error; err != nil {
		t.Fatalf("load surviving account: %v", err)
	}

	if !got.CanCreate || !got.IsAdmin || got.LDAPDN != "cn="+dup {
		t.Errorf("survivor = canCreate %v, isAdmin %v, ldapDN %q; want flags OR-ed and ldap dn carried over", got.CanCreate, got.IsAdmin, got.LDAPDN)
	}

	count := func(sql string, args ...any) int64 {
		t.Helper()

		var n int64
		if err := st.db.WithContext(t.Context()).Raw(sql, args...).Row().Scan(&n); err != nil {
			t.Fatalf("count %q: %v", sql, err)
		}

		return n
	}

	checks := []struct {
		name string
		got  int64
		want int64
	}{
		{"duplicate deleted", count(`SELECT count(*) FROM users WHERE username = ?`, dup), 0},
		{"unrelated account kept", count(`SELECT count(*) FROM users WHERE username = ?`, alone), 1},
		{"map ownership moved", count(`SELECT count(*) FROM maps WHERE uuid = ? AND owner_id = ?`, dupMap, keepID), 1},
		{"shared grant merged", count(`SELECT count(*) FROM map_permissions WHERE map_uuid = ? AND username = ? AND can_view AND can_edit`, shared, keep), 1},
		{"dup-only grant moved", count(`SELECT count(*) FROM map_permissions WHERE map_uuid = ? AND username = ? AND can_delete`, dupOnly, keep), 1},
		{"groups merged", count(`SELECT count(*) FROM group_members WHERE username = ? AND group_id IN (?, ?)`, keep, g1, g2), 2},
		{"api key moved", count(`SELECT count(*) FROM api_keys WHERE id = ? AND username = ?`, keyID, keep), 1},
		{"refresh token moved", count(`SELECT count(*) FROM refresh_tokens WHERE token_hash = ? AND username = ?`, "hash-"+sfx, keep), 1},
		{"unique index built", count(`SELECT count(*) FROM pg_indexes WHERE indexname = ?`, oidcSubjectIndex), 1},
	}

	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestCreateOIDCUserConcurrentSameSubject(t *testing.T) {
	t.Parallel()

	st := newTestStore(t)
	sfx := uuid.NewString()[:8]
	subject := "race-" + sfx

	const n = 8

	var wg sync.WaitGroup

	usernames := make([]string, n)
	errs := make([]error, n)

	for i := range n {
		wg.Go(func() {
			// Different issuers and preferred usernames, as when the same
			// person signs in via several issuers at once.
			u, err := st.CreateOIDCUser(t.Context(), "racer-"+sfx+"-"+strconv.Itoa(i), "https://issuer-"+strconv.Itoa(i)+".example.com", subject)
			usernames[i], errs[i] = u.Username, err
		})
	}

	wg.Wait()

	for i := range n {
		if errs[i] != nil {
			t.Fatalf("CreateOIDCUser #%d: %v", i, errs[i])
		}

		if usernames[i] != usernames[0] {
			t.Fatalf("CreateOIDCUser returned different accounts: %q and %q", usernames[0], usernames[i])
		}
	}

	found, err := st.FindUserByOIDCSubject(t.Context(), subject)
	if err != nil || found != usernames[0] {
		t.Fatalf("FindUserByOIDCSubject = (%q, %v), want %q", found, err, usernames[0])
	}

	// A late loser of the race, deterministically: the subject is already
	// linked, so the insert hits the unique index and the existing account
	// comes back.
	late, err := st.CreateOIDCUser(t.Context(), "late-"+sfx, "https://late.example.com", subject)
	if err != nil || late.Username != usernames[0] {
		t.Fatalf("CreateOIDCUser for a linked subject = (%q, %v), want %q", late.Username, err, usernames[0])
	}
}
