package postgres

import (
	"context"
	_ "embed"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// schemaV7 is pg_dump --schema-only of a database v7.0.0's AutoMigrate created,
// the oldest schema the baseline migration accepts.
//
//go:embed testdata/schema_v7.0.0.sql
var schemaV7 string

// newEmptyDatabase creates a database of its own on TEST_DATABASE_URL's server
// and returns its URL; the database is dropped when the test ends.
func newEmptyDatabase(t *testing.T) string {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}

	admin, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	name := "tiles_migrate_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		_ = admin.Close(context.Background())

		t.Fatalf("create database: %v", err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database %s: %v", name, err)
		}

		_ = admin.Close(ctx)
	})

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}

	u.Path = "/" + name

	return u.String()
}

func openStore(t *testing.T, dsn string) *Store {
	t.Helper()

	s, err := NewStore(t.Context(), dsn)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	t.Cleanup(s.Close)

	return s
}

// execScript runs sql on a connection of its own, since a pg_dump script
// clears the session's search_path.
func execScript(t *testing.T, dsn, sql string) {
	t.Helper()

	conn, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()

	if _, err := conn.Exec(t.Context(), sql); err != nil {
		t.Fatalf("exec script: %v", err)
	}
}

// TestMigrateConcurrently is what instances starting together, and test
// binaries sharing TEST_DATABASE_URL, do: goose's advisory lock must apply the
// migrations once instead of racing.
func TestMigrateConcurrently(t *testing.T) {
	t.Parallel()

	s := openStore(t, newEmptyDatabase(t))

	const instances = 4

	var wg sync.WaitGroup

	errs := make([]error, instances)

	for i := range instances {
		wg.Go(func() { errs[i] = s.Migrate(t.Context()) })
	}

	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("Migrate %d: %v", i, err)
		}
	}
}

// TestMigrateAdoptsV7Schema checks that the baseline accepts a database
// v7.0.0's AutoMigrate created and leaves it with the same schema as a new
// one.
func TestMigrateAdoptsV7Schema(t *testing.T) {
	t.Parallel()

	freshDSN := newEmptyDatabase(t)
	fresh := openStore(t, freshDSN)

	if err := fresh.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate fresh database: %v", err)
	}

	upgradedDSN := newEmptyDatabase(t)
	execScript(t, upgradedDSN, schemaV7)

	upgraded := openStore(t, upgradedDSN)
	if err := upgraded.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate v7.0.0 database: %v", err)
	}

	want := describeSchema(t, fresh)
	got := describeSchema(t, upgraded)

	for _, line := range diffLines(want, got) {
		t.Error(line)
	}

	// A second run must find nothing to do.
	if err := upgraded.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate again: %v", err)
	}
}

// TestMigrateKitTokensDown checks that 00003 goes back to the old token
// tables and that the next Migrate brings tmd-kit's back.
func TestMigrateKitTokensDown(t *testing.T) {
	t.Parallel()

	s := openStore(t, newEmptyDatabase(t))
	if err := s.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	db := stdlib.OpenDBFromPool(s.db)

	t.Cleanup(func() { _ = db.Close() })

	provider, err := newMigrationProvider(db)
	if err != nil {
		t.Fatalf("newMigrationProvider: %v", err)
	}

	if _, err := provider.DownTo(t.Context(), 2); err != nil {
		t.Fatalf("DownTo 2: %v", err)
	}

	if got := apiTokenOwnerColumn(t, s); got != "username" {
		t.Errorf("after the down migration api_tokens is owned by %q, want username", got)
	}

	if err := s.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate again: %v", err)
	}

	if got := apiTokenOwnerColumn(t, s); got != "owner" {
		t.Errorf("after migrating again api_tokens is owned by %q, want owner", got)
	}
}

// apiTokenOwnerColumn tells the old api_tokens (username) from tmd-kit's
// (owner).
func apiTokenOwnerColumn(t *testing.T, s *Store) string {
	t.Helper()

	got, err := queryColumn[string](t.Context(), s.db, `SELECT column_name::text FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'api_tokens' AND column_name IN ('username', 'owner')`)
	if err != nil || len(got) != 1 {
		t.Fatalf("api_tokens owner column: %v, %v", got, err)
	}

	return got[0]
}

func TestMigrateRefusesPreV7Database(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		legacy string
	}{
		{"local password", `ALTER TABLE users ADD COLUMN password_hash text`},
		{"ldap user", `ALTER TABLE users ADD COLUMN ldap_dn text`},
		{"ldap group", `ALTER TABLE groups ADD COLUMN ldap_group_dn text`},
		{"sync remote api key", `ALTER TABLE sync_remotes ADD COLUMN remote_api_key_id uuid`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dsn := newEmptyDatabase(t)
			execScript(t, dsn, schemaV7)
			execScript(t, dsn, tt.legacy)

			err := openStore(t, dsn).Migrate(t.Context())
			if err == nil || !strings.Contains(err.Error(), "predates tileserve-go v7.0.0") {
				t.Fatalf("Migrate = %v, want the pre-v7.0.0 refusal", err)
			}
		})
	}
}

// describeSchema lists the public schema's columns, indexes and constraints,
// one sorted line each. Column order is left out: AutoMigrate appended the
// columns that later releases added.
func describeSchema(t *testing.T, s *Store) []string {
	t.Helper()

	queries := []string{
		`SELECT format('column %s.%s %s nullable=%s default=%s', table_name, column_name, data_type, is_nullable,
			coalesce(column_default, '-'))
		FROM information_schema.columns WHERE table_schema = 'public'`,
		`SELECT format('index %s %s', indexname, indexdef) FROM pg_indexes WHERE schemaname = 'public'`,
		`SELECT format('constraint %s.%s %s', c.conrelid::regclass, c.conname, pg_get_constraintdef(c.oid))
		FROM pg_constraint c JOIN pg_namespace n ON n.oid = c.connamespace WHERE n.nspname = 'public'`,
	}

	var lines []string

	for _, q := range queries {
		got, err := queryColumn[string](t.Context(), s.db, q)
		if err != nil {
			t.Fatalf("describe schema: %v", err)
		}

		lines = append(lines, got...)
	}

	slices.Sort(lines)

	return lines
}

func diffLines(want, got []string) []string {
	var diff []string

	for _, l := range want {
		if !slices.Contains(got, l) {
			diff = append(diff, "missing: "+l)
		}
	}

	for _, l := range got {
		if !slices.Contains(want, l) {
			diff = append(diff, "unexpected: "+l)
		}
	}

	return diff
}
