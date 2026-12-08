package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"nilswitt.dev/tmd-tiles/internal/events"
)

// cacheTTL bounds how long a permission or visibility change takes to reach
// cached reads.
const (
	cacheTTL      = 15 * time.Second
	mapVersionTTL = 30 * time.Minute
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
	db                  *pgxpool.Pool
	mapCache            *ttlCache[uuid.UUID, MapRecord]
	currentVersionCache *ttlCache[uuid.UUID, string]
	permsCache          *ttlCache[string, Permissions]
	mapPermCache        *ttlCache[mapPermKey, MapPermission]
	mapAliasCache       *ttlCache[mapAliasKey, string]
	apiKeyCache         *ttlCache[uuid.UUID, apiKeySigningKey]
	apiKeyScopeCache    *ttlCache[apiKeyScopeKey, apiKeyScopeEntry]
	mcpTokenCache       *ttlCache[string, resolvedMCPToken]
	apiTokenCache       *ttlCache[string, resolvedAPIToken]

	// publisher is nil until SetPublisher, discarding events.
	publisher events.Publisher
}

// NewStore connects to dsn and pings it.
func NewStore(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	// Bounded so a traffic spike can't open unlimited connections.
	cfg.MaxConns = 20
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute

	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := db.Ping(pingCtx); err != nil {
		db.Close()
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
		mcpTokenCache:       newTTLCache[string, resolvedMCPToken](cacheTTL),
		apiTokenCache:       newTTLCache[string, resolvedAPIToken](cacheTTL),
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

// Ping checks that the database answers: the readiness check.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.db.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	return nil
}

// Close closes the connection pool.
func (s *Store) Close() {
	s.db.Close()
}

// querier is what the pool and a transaction share, so a helper can run
// inside a caller's transaction or on its own.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// queryAll scans every row into a T by column name (the fields' db tags). The
// result is never nil, so an empty list encodes as [] in JSON.
func queryAll[T any](ctx context.Context, q querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByName[T])
}

// queryOne is queryAll for one row: an error matching pgx.ErrNoRows reports
// none.
func queryOne[T any](ctx context.Context, q querier, sql string, args ...any) (T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		var zero T
		return zero, err
	}

	return pgx.CollectOneRow(rows, pgx.RowToStructByName[T])
}

// queryColumn collects a single-column result. Like queryAll it never returns
// a nil slice.
func queryColumn[T any](ctx context.Context, q querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowTo[T])
}

// conds builds a WHERE clause from optional conditions, numbering the
// placeholders of their arguments.
type conds struct {
	list []string
	args []any
}

// arg records v and returns its placeholder.
func (c *conds) arg(v any) string {
	c.args = append(c.args, v)
	return "$" + strconv.Itoa(len(c.args))
}

func (c *conds) add(cond string) {
	c.list = append(c.list, cond)
}

// where returns " WHERE ..." or nothing without conditions.
func (c *conds) where() string {
	if len(c.list) == 0 {
		return ""
	}

	return " WHERE " + strings.Join(c.list, " AND ")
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

	err := s.db.QueryRow(ctx, `
		SELECT
			bool_or(can_create), bool_or(can_edit), bool_or(can_delete),
			bool_or(can_edit_geo_objects), bool_or(can_delete_geo_objects),
			bool_or(can_view_all), bool_or(can_view_all_versions), bool_or(is_admin)
		FROM (
			SELECT can_create, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all, can_view_all_versions, is_admin
			FROM users WHERE username = $1
			UNION ALL
			SELECT g.can_create, g.can_edit, g.can_delete, g.can_edit_geo_objects, g.can_delete_geo_objects, g.can_view_all, g.can_view_all_versions, g.is_admin
			FROM groups g
			JOIN group_members gm ON gm.group_id = g.id
			WHERE gm.username = $1
		) combined
	`, username).Scan(&p.CanCreate, &p.CanEdit, &p.CanDelete, &p.CanEditGeoObjects, &p.CanDeleteGeoObjects, &p.CanViewAll, &p.CanViewAllVersions, &p.IsAdmin)
	if err != nil {
		return Permissions{}, fmt.Errorf("get permissions for %q: %w", username, err)
	}

	s.permsCache.set(username, p)

	return p, nil
}

func isPgErrCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
