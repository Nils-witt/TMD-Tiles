package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"nilswitt.dev/tileserve-go/internal/events"
)

// ErrInvalidCredentials reports a wrong username or password.
var ErrInvalidCredentials = errors.New("invalid credentials")

// cacheTTL bounds how long a permission or visibility change takes to reach
// cached reads.
const (
	cacheTTL      = 15 * time.Second
	mapVersionTTL = 30 * time.Minute
)

const (
	colName      = "name"
	colUpdatedBy = "updated_by"
	colUpdatedAt = "updated_at"
)

type mapPermKey struct {
	mapID    uuid.UUID
	username string
}

type apiKeyScopeKey struct {
	apiKeyID uuid.UUID
	mapUUID  uuid.UUID
}

// Store is the PostgreSQL persistence layer.
type Store struct {
	db                  *gorm.DB
	mapCache            *ttlCache[uuid.UUID, MapRecord]
	currentVersionCache *ttlCache[uuid.UUID, string]
	permsCache          *ttlCache[string, Permissions]
	mapPermCache        *ttlCache[mapPermKey, MapPermission]
	mapAliasCache       *ttlCache[mapAliasKey, string]
	apiKeyCache         *ttlCache[uuid.UUID, apiKeySigningKey]
	apiKeyScopeCache    *ttlCache[apiKeyScopeKey, apiKeyScopeEntry]
	loginSessionCache   *ttlCache[uuid.UUID, bool]
	mcpTokenCache       *ttlCache[string, resolvedMCPToken]

	// publisher is nil until SetPublisher, discarding events.
	publisher events.Publisher
}

// NewStore connects to dsn and pings it.
func NewStore(ctx context.Context, dsn string) (*Store, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB: %w", err)
	}

	// Bounded so a traffic spike can't open unlimited connections.
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(2)
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetConnMaxIdleTime(30 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &Store{
		db:                  db,
		mapCache:            newTTLCache[uuid.UUID, MapRecord](cacheTTL),
		currentVersionCache: newTTLCache[uuid.UUID, string](mapVersionTTL),
		permsCache:          newTTLCache[string, Permissions](cacheTTL),
		mapPermCache:        newTTLCache[mapPermKey, MapPermission](cacheTTL),
		mapAliasCache:       newTTLCache[mapAliasKey, string](cacheTTL),
		apiKeyCache:         newTTLCache[uuid.UUID, apiKeySigningKey](cacheTTL),
		apiKeyScopeCache:    newTTLCache[apiKeyScopeKey, apiKeyScopeEntry](cacheTTL),
		loginSessionCache:   newTTLCache[uuid.UUID, bool](cacheTTL),
		mcpTokenCache:       newTTLCache[string, resolvedMCPToken](cacheTTL),
	}, nil
}

// SetPublisher isn't safe for concurrent use with PublishEvent: call it before
// sharing s.
func (s *Store) SetPublisher(p events.Publisher) {
	s.publisher = p
}

// PublishEvent never blocks or fails: like the audit log, notification must not
// turn an applied change into an error.
func (s *Store) PublishEvent(ev events.Event) {
	if s.publisher != nil {
		s.publisher.Publish(ev)
	}
}

// Close closes the connection pool.
func (s *Store) Close() {
	if sqlDB, err := s.db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

// Migrate brings the schema to its current shape: AutoMigrate, then raw SQL for
// what struct tags can't express (foreign keys, including composite ones,
// partial and ordered indexes, defaults, drops) and data fix-ups. It is
// idempotent and runs on every startup; there is no migration history.
func (s *Store) Migrate(ctx context.Context) error {
	db := s.db.WithContext(ctx)

	if err := autoMigrate(db); err != nil {
		return err
	}

	if err := addConstraintsIfMissing(db, foreignKeys); err != nil {
		return err
	}

	if err := mergeDuplicateOIDCSubjects(db); err != nil {
		return err
	}

	if err := retireLDAPLinks(db); err != nil {
		return err
	}

	for _, stmt := range droppedIndexes {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("drop index: %w", err)
		}
	}

	for _, stmt := range secondaryIndexes {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("create index: %w", err)
		}
	}

	for _, stmt := range columnDefaults {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("set column default: %w", err)
		}
	}

	for _, stmt := range droppedColumns {
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("drop column: %w", err)
		}
	}

	return nil
}

// autoMigrate first revokes the MCP tokens that predate grants, which has to
// happen before their grant columns exist.
func autoMigrate(db *gorm.DB) error {
	if err := revokeUngrantedMCPTokens(db); err != nil {
		return err
	}

	if err := db.AutoMigrate(
		&UserRecord{},
		&MapRecord{},
		&mapVersionModel{},
		&GeoObjectRecord{},
		&mapLayerModel{},
		&geoObjectGroupModel{},
		&geoObjectGroupMemberModel{},
		&mapPermissionModel{},
		&loginSessionModel{},
		&refreshTokenModel{},
		&mapVersionAliasModel{},
		&APIKeyRecord{},
		&MCPTokenRecord{},
		&mcpTokenMapModel{},
		&SyncRemote{},
		&syncRemoteMapModel{},
		&apiKeyScopeModel{},
		&AuditLogEntry{},
		&GroupRecord{},
		&groupMemberModel{},
		&groupMapPermissionModel{},
	); err != nil {
		return fmt.Errorf("automigrate: %w", err)
	}

	return nil
}

type namedConstraint struct {
	name string
	sql  string
}

// foreignKeys are hand-written rather than GORM associations, so each
// relationship's on-delete behavior is plainly auditable, and because struct
// tags can't express the composite keys against map_versions and
// geo_object_groups.
var foreignKeys = []namedConstraint{
	{"fk_maps_owner", `ALTER TABLE maps ADD CONSTRAINT fk_maps_owner FOREIGN KEY (owner_id) REFERENCES users(id)`},
	{"fk_maps_sync_remote", `ALTER TABLE maps ADD CONSTRAINT fk_maps_sync_remote FOREIGN KEY (sync_remote_id) REFERENCES sync_remotes(id) ON DELETE SET NULL`},
	{"fk_map_versions_map", `ALTER TABLE map_versions ADD CONSTRAINT fk_map_versions_map FOREIGN KEY (map_uuid) REFERENCES maps(uuid) ON DELETE CASCADE`},
	{"fk_geo_objects_map_version", `ALTER TABLE geo_objects ADD CONSTRAINT fk_geo_objects_map_version FOREIGN KEY (map_uuid, version) REFERENCES map_versions(map_uuid, version) ON DELETE CASCADE`},
	{"fk_map_version_layers_map_version", `ALTER TABLE map_version_layers ADD CONSTRAINT fk_map_version_layers_map_version FOREIGN KEY (map_uuid, version) REFERENCES map_versions(map_uuid, version) ON DELETE CASCADE`},
	{"fk_geo_object_groups_map_version", `ALTER TABLE geo_object_groups ADD CONSTRAINT fk_geo_object_groups_map_version FOREIGN KEY (map_uuid, version) REFERENCES map_versions(map_uuid, version) ON DELETE CASCADE`},
	{"fk_geo_object_group_members_object", `ALTER TABLE geo_object_group_members ADD CONSTRAINT fk_geo_object_group_members_object FOREIGN KEY (geo_object_uuid) REFERENCES geo_objects(uuid) ON DELETE CASCADE`},
	{"fk_geo_object_group_members_group", `ALTER TABLE geo_object_group_members ADD CONSTRAINT fk_geo_object_group_members_group FOREIGN KEY (map_uuid, version, group_name) REFERENCES geo_object_groups(map_uuid, version, name) ON DELETE CASCADE`},
	{"fk_map_permissions_map", `ALTER TABLE map_permissions ADD CONSTRAINT fk_map_permissions_map FOREIGN KEY (map_uuid) REFERENCES maps(uuid) ON DELETE CASCADE`},
	{"fk_map_permissions_user", `ALTER TABLE map_permissions ADD CONSTRAINT fk_map_permissions_user FOREIGN KEY (username) REFERENCES users(username) ON DELETE CASCADE`},
	{"fk_refresh_tokens_user", `ALTER TABLE refresh_tokens ADD CONSTRAINT fk_refresh_tokens_user FOREIGN KEY (username) REFERENCES users(username) ON DELETE CASCADE`},
	{"fk_refresh_tokens_session", `ALTER TABLE refresh_tokens ADD CONSTRAINT fk_refresh_tokens_session FOREIGN KEY (session_id) REFERENCES login_sessions(id) ON DELETE CASCADE`},
	{"fk_login_sessions_user", `ALTER TABLE login_sessions ADD CONSTRAINT fk_login_sessions_user FOREIGN KEY (username) REFERENCES users(username) ON DELETE CASCADE`},
	{"fk_map_version_aliases_map", `ALTER TABLE map_version_aliases ADD CONSTRAINT fk_map_version_aliases_map FOREIGN KEY (map_uuid) REFERENCES maps(uuid) ON DELETE CASCADE`},
	{"fk_map_version_aliases_map_version", `ALTER TABLE map_version_aliases ADD CONSTRAINT fk_map_version_aliases_map_version FOREIGN KEY (map_uuid, version) REFERENCES map_versions(map_uuid, version) ON DELETE CASCADE`},
	{"fk_api_keys_user", `ALTER TABLE api_keys ADD CONSTRAINT fk_api_keys_user FOREIGN KEY (username) REFERENCES users(username) ON DELETE CASCADE`},
	{"fk_mcp_tokens_user", `ALTER TABLE mcp_tokens ADD CONSTRAINT fk_mcp_tokens_user FOREIGN KEY (username) REFERENCES users(username) ON DELETE CASCADE`},
	{"fk_mcp_token_maps_token", `ALTER TABLE mcp_token_maps ADD CONSTRAINT fk_mcp_token_maps_token FOREIGN KEY (token_id) REFERENCES mcp_tokens(id) ON DELETE CASCADE`},
	{"fk_mcp_token_maps_map", `ALTER TABLE mcp_token_maps ADD CONSTRAINT fk_mcp_token_maps_map FOREIGN KEY (map_uuid) REFERENCES maps(uuid) ON DELETE CASCADE`},
	{"fk_sync_remote_maps_remote", `ALTER TABLE sync_remote_maps ADD CONSTRAINT fk_sync_remote_maps_remote FOREIGN KEY (remote_id) REFERENCES sync_remotes(id) ON DELETE CASCADE`},
	{"fk_api_key_scopes_key", `ALTER TABLE api_key_scopes ADD CONSTRAINT fk_api_key_scopes_key FOREIGN KEY (api_key_id) REFERENCES api_keys(id) ON DELETE CASCADE`},
	{"fk_api_key_scopes_map", `ALTER TABLE api_key_scopes ADD CONSTRAINT fk_api_key_scopes_map FOREIGN KEY (map_uuid) REFERENCES maps(uuid) ON DELETE CASCADE`},
	{"fk_group_members_group", `ALTER TABLE group_members ADD CONSTRAINT fk_group_members_group FOREIGN KEY (group_id) REFERENCES groups(id) ON DELETE CASCADE`},
	{"fk_group_members_user", `ALTER TABLE group_members ADD CONSTRAINT fk_group_members_user FOREIGN KEY (username) REFERENCES users(username) ON DELETE CASCADE`},
	{"fk_group_map_permissions_map", `ALTER TABLE group_map_permissions ADD CONSTRAINT fk_group_map_permissions_map FOREIGN KEY (map_uuid) REFERENCES maps(uuid) ON DELETE CASCADE`},
	{"fk_group_map_permissions_group", `ALTER TABLE group_map_permissions ADD CONSTRAINT fk_group_map_permissions_group FOREIGN KEY (group_id) REFERENCES groups(id) ON DELETE CASCADE`},
}

// Postgres has no "ADD CONSTRAINT IF NOT EXISTS", so each one is checked by
// name first.
func addConstraintsIfMissing(db *gorm.DB, constraints []namedConstraint) error {
	for _, c := range constraints {
		var exists bool
		if err := db.Raw(`SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = ?)`, c.name).Scan(&exists).Error; err != nil {
			return fmt.Errorf("check constraint %s: %w", c.name, err)
		}

		if exists {
			continue
		}

		if err := db.Exec(c.sql).Error; err != nil {
			return fmt.Errorf("add constraint %s: %w", c.name, err)
		}
	}

	return nil
}

// oidcSubjectIndex's name is also how CreateOIDCUser tells a subject conflict
// from a username conflict.
const oidcSubjectIndex = "idx_users_oidc_subject_unique"

var droppedIndexes = []string{
	// Superseded by oidcSubjectIndex.
	`DROP INDEX IF EXISTS idx_users_oidc_identity`,
	`DROP INDEX IF EXISTS idx_users_oidc_subject`,
	// LDAP login was removed.
	`DROP INDEX IF EXISTS idx_users_ldap_identity`,
	`DROP INDEX IF EXISTS idx_groups_ldap_dn`,
}

// secondaryIndexes are the partial and multi-column indexes GORM's tags can't
// express.
var secondaryIndexes = []string{
	`CREATE INDEX IF NOT EXISTS idx_geo_objects_map_version ON geo_objects (map_uuid, version)`,
	`CREATE INDEX IF NOT EXISTS idx_geo_object_group_members_group ON geo_object_group_members (map_uuid, version, group_name)`,
	`CREATE INDEX IF NOT EXISTS idx_api_keys_username ON api_keys (username)`,
	`CREATE INDEX IF NOT EXISTS idx_mcp_tokens_username ON mcp_tokens (username)`,
	`CREATE INDEX IF NOT EXISTS idx_api_key_scopes_api_key ON api_key_scopes (api_key_id)`,
	`CREATE INDEX IF NOT EXISTS idx_group_members_username ON group_members (username)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_logs_occurred_at ON audit_logs (occurred_at DESC, id DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_logs_entity ON audit_logs (entity_type, entity_id)`,
	`CREATE INDEX IF NOT EXISTS idx_audit_logs_actor ON audit_logs (actor)`,
	`CREATE INDEX IF NOT EXISTS idx_login_sessions_username ON login_sessions (username)`,
	`CREATE INDEX IF NOT EXISTS idx_refresh_tokens_session ON refresh_tokens (session_id)`,
	// '' means "not linked", so the partial unique indexes exclude it.
	// Duplicate subjects are merged first (see mergeDuplicateOIDCSubjects).
	`CREATE UNIQUE INDEX IF NOT EXISTS ` + oidcSubjectIndex + ` ON users (oidc_subject) WHERE oidc_subject <> ''`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_groups_oidc_claim ON groups (oidc_group_claim) WHERE oidc_group_claim <> ''`,
	// Not unique: one provider session can sign in from several tabs, and a
	// back-channel logout ends them all.
	`CREATE INDEX IF NOT EXISTS idx_login_sessions_oidc_sid ON login_sessions (oidc_sid) WHERE oidc_sid <> ''`,
}

// columnDefaults aren't GORM `default:` tags, because GORM replaces a zero
// value with a literal tagged default on create: an explicit can_create false
// would silently become true. Plain ALTER COLUMN gives inserts that omit the
// column the same default without that.
var columnDefaults = []string{
	`ALTER TABLE users ALTER COLUMN can_create SET DEFAULT true`,
	`ALTER TABLE users ALTER COLUMN can_edit SET DEFAULT true`,
	`ALTER TABLE users ALTER COLUMN can_delete SET DEFAULT true`,
	`ALTER TABLE users ALTER COLUMN can_edit_geo_objects SET DEFAULT true`,
	`ALTER TABLE users ALTER COLUMN can_delete_geo_objects SET DEFAULT true`,
	`ALTER TABLE users ALTER COLUMN is_admin SET DEFAULT true`,
	`ALTER TABLE sync_remotes ALTER COLUMN enabled SET DEFAULT true`,
	`ALTER TABLE sync_remotes ALTER COLUMN sync_all_maps SET DEFAULT true`,
	`ALTER TABLE sync_remotes ALTER COLUMN poll_interval_sec SET DEFAULT 300`,
}

// droppedColumns are needed because AutoMigrate never drops columns.
var droppedColumns = []string{
	// Every remote is now authenticated with this server's own UUID.
	`ALTER TABLE sync_remotes DROP COLUMN IF EXISTS remote_api_key_id`,
	// retireLDAPLinks has already cleared what depended on these.
	`ALTER TABLE users DROP COLUMN IF EXISTS ldap_dn`,
	`ALTER TABLE groups DROP COLUMN IF EXISTS ldap_group_dn`,
}

// retireLDAPLinks clears what LDAP login left behind before droppedColumns
// removes its columns:
//
//   - memberships of LDAP-linked groups, which nothing would sync again. The
//     groups stay for an admin to relink or delete.
//   - refresh tokens of LDAP accounts, which have no usable password. The
//     accounts and what they own stay.
//
// It does nothing once the columns are gone.
func retireLDAPLinks(db *gorm.DB) error {
	migrator := db.Migrator()

	var stmts []string

	if migrator.HasColumn("groups", "ldap_group_dn") {
		stmts = append(stmts, `DELETE FROM group_members WHERE group_id IN (SELECT id FROM groups WHERE ldap_group_dn <> '')`)
	}

	if migrator.HasColumn("users", "ldap_dn") {
		stmts = append(stmts, `DELETE FROM refresh_tokens WHERE username IN (SELECT username FROM users WHERE ldap_dn <> '')`)
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		for _, stmt := range stmts {
			if err := tx.Exec(stmt).Error; err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("retire ldap links: %w", err)
	}

	return nil
}

// dummyPasswordHash makes every failed login cost the same bcrypt work, so
// response timing doesn't reveal which usernames exist.
var dummyPasswordHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("tileserve-go timing dummy"), bcrypt.DefaultCost)
	if err != nil {
		// Only possible for a password over 72 bytes or an invalid cost.
		panic(fmt.Sprintf("store: generate dummy password hash: %v", err))
	}

	return hash
})

// Authenticate returns ErrInvalidCredentials for an unknown username and a
// wrong password alike, taking about as long for either. A failed lookup is
// returned wrapped instead.
func (s *Store) Authenticate(ctx context.Context, username, password string) error {
	var hash string

	err := s.db.WithContext(ctx).Raw(`SELECT password_hash FROM users WHERE username = ?`, username).Row().Scan(&hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("look up password hash: %w", err)
	}

	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(password))
		return ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return ErrInvalidCredentials
	}

	return nil
}

// Permissions are a user's global capabilities. The geo object flags don't
// extend to the map itself, its versions or aliases.
type Permissions struct {
	CanCreate           bool `json:"canCreate"`
	CanEdit             bool `json:"canEdit"`
	CanDelete           bool `json:"canDelete"`
	CanEditGeoObjects   bool `json:"canEditGeoObjects"`
	CanDeleteGeoObjects bool `json:"canDeleteGeoObjects"`
	CanViewAll          bool `json:"canViewAll"`
	// Without CanViewAllVersions (or a flag in GrantsAllVersions), viewers only
	// get a map's current version.
	CanViewAllVersions bool `json:"canViewAllVersions"`
	IsAdmin            bool `json:"isAdmin"`
}

// GrantsMapVisibility reports whether p makes every map visible regardless of
// its settings or grants: every flag implies view.
func (p Permissions) GrantsMapVisibility() bool {
	return p.IsAdmin || p.CanEdit || p.CanDelete || p.CanEditGeoObjects || p.CanDeleteGeoObjects || p.CanViewAll || p.CanViewAllVersions
}

// GrantsAllVersions holds for admins and anyone who can modify maps or geo
// objects, who act on other versions anyway. CanViewAll only covers the current
// version.
func (p Permissions) GrantsAllVersions() bool {
	return p.IsAdmin || p.CanEdit || p.CanDelete || p.CanEditGeoObjects || p.CanDeleteGeoObjects || p.CanViewAllVersions
}

// GetPermissions ORs username's global permissions with those of their groups.
// Results are cached, since every authenticated request needs them. For an
// unknown username bool_or over zero rows is NULL, which fails the Scan.
func (s *Store) GetPermissions(ctx context.Context, username string) (Permissions, error) {
	if p, ok := s.permsCache.get(username); ok {
		return p, nil
	}

	var p Permissions

	err := s.db.WithContext(ctx).Raw(`
		SELECT
			bool_or(can_create), bool_or(can_edit), bool_or(can_delete),
			bool_or(can_edit_geo_objects), bool_or(can_delete_geo_objects),
			bool_or(can_view_all), bool_or(can_view_all_versions), bool_or(is_admin)
		FROM (
			SELECT can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all, can_view_all_versions, is_admin
			FROM users WHERE username = ?
			UNION ALL
			SELECT g.can_create, g.can_edit, g.can_delete, g.can_edit_geo_objects, g.can_delete_geo_objects, g.can_view_all, g.can_view_all_versions, g.is_admin
			FROM groups g
			JOIN group_members gm ON gm.group_id = g.id
			WHERE gm.username = ?
		) combined
	`, username, username).Row().Scan(&p.CanCreate, &p.CanEdit, &p.CanDelete, &p.CanEditGeoObjects, &p.CanDeleteGeoObjects, &p.CanViewAll, &p.CanViewAllVersions, &p.IsAdmin)
	if err != nil {
		return Permissions{}, fmt.Errorf("get permissions for %q: %w", username, err)
	}

	s.permsCache.set(username, p)

	return p, nil
}

// SeedUser bootstraps the first account with every permission and reports
// whether it created it. It does nothing if username is taken.
func (s *Store) SeedUser(ctx context.Context, username, password string) (created bool, err error) {
	hash, err := hashPassword(password)
	if err != nil {
		return false, err
	}

	u := UserRecord{
		Username:            username,
		PasswordHash:        hash,
		CanCreate:           true,
		CanEdit:             true,
		CanDelete:           true,
		CanEditGeoObjects:   true,
		CanDeleteGeoObjects: true,
		IsAdmin:             true,
	}

	res := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&u)
	if res.Error != nil {
		return false, fmt.Errorf("seed user %q: %w", username, res.Error)
	}

	return res.RowsAffected > 0, nil
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}

	return string(hash), nil
}

func isPgErrCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
