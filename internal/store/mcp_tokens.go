package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MCPTokenPrefix lets /mcp tell an MCP token from a JWT without a lookup, and
// lets secret scanners recognize a leaked one.
const MCPTokenPrefix = "tsmcp_"

// MaxMCPTokensPerUser keeps a script stuck in a loop from filling the table.
const MaxMCPTokensPerUser = 25

var (
	// ErrInvalidMCPToken reports an unknown, revoked or expired MCP token.
	ErrInvalidMCPToken = errors.New("invalid, revoked or expired mcp token")
	// ErrMCPTokenNotFound reports a missing MCP token.
	ErrMCPTokenNotFound = errors.New("mcp token not found")
	// ErrTooManyMCPTokens reports a user at MaxMCPTokensPerUser.
	ErrTooManyMCPTokens = fmt.Errorf("a user may hold at most %d mcp tokens", MaxMCPTokensPerUser)
	// ErrMCPTokenMapNotFound reports a token map list naming an unknown map.
	ErrMCPTokenMapNotFound = errors.New("map does not exist")
)

// MCPTokenAccess is what an MCP token may do within one area. Write and Delete
// imply Read, since an agent has to find something before changing it.
type MCPTokenAccess struct {
	Read   bool `json:"read"`
	Write  bool `json:"write"`
	Delete bool `json:"delete"`
}

func (a MCPTokenAccess) normalized() MCPTokenAccess {
	a.Read = a.Read || a.Write || a.Delete
	return a
}

// MCPTokenGrants narrow what the token's owner may do. The zero value grants
// nothing, and grants can't change after creation, except that a map the token
// creates or copies is added to MapIDs (see AddMCPTokenMap).
//
// Maps covers maps, their versions, aliases and owner; Layers the GeoJSON
// layers; GeoObjects the geo objects and their groups. CreateMaps allows
// creating and copying maps; copying also needs read access. A token only
// reaches the maps in MapIDs, or all its owner sees if AllMaps is set.
type MCPTokenGrants struct {
	Maps       MCPTokenAccess `json:"maps"`
	Layers     MCPTokenAccess `json:"layers"`
	GeoObjects MCPTokenAccess `json:"geoObjects"`
	CreateMaps bool           `json:"createMaps"`
	AllMaps    bool           `json:"allMaps"`
	// MapIDs lives in mcp_token_maps. It is empty when AllMaps is set.
	MapIDs []uuid.UUID `json:"mapIds"`
}

// MapAllowed ignores areas.
func (g MCPTokenGrants) MapAllowed(mapID uuid.UUID) bool {
	return g.AllMaps || slices.Contains(g.MapIDs, mapID)
}

// normalized returns g as stored: Write and Delete imply Read, and MapIDs is
// sorted, deduplicated, non-nil and empty under AllMaps.
func (g MCPTokenGrants) normalized() MCPTokenGrants {
	g.Maps = g.Maps.normalized()
	g.Layers = g.Layers.normalized()
	g.GeoObjects = g.GeoObjects.normalized()

	if g.AllMaps {
		g.MapIDs = []uuid.UUID{}
		return g
	}

	ids := slices.Clone(g.MapIDs)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	g.MapIDs = append([]uuid.UUID{}, slices.Compact(ids)...)

	return g
}

// MCPTokenRecord is a long-lived bearer token valid only on /mcp, limited to
// its Grants. Only its SHA3-256 digest is stored.
type MCPTokenRecord struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	TokenHash string    `json:"-"`
	// Hint (e.g. "tsmcp_…a1B2") recognizes a token without allowing its use.
	Hint       string         `json:"hint"`
	Grants     MCPTokenGrants `json:"grants"`
	CreatedAt  time.Time      `json:"createdAt"`
	ExpiresAt  *time.Time     `json:"expiresAt,omitempty"`
	LastUsedAt *time.Time     `json:"lastUsedAt,omitempty"`
	RevokedAt  *time.Time     `json:"-"`
}

//nolint:gosec // G101: column names, not a credential
const mcpTokenColumns = `id, username, name, token_hash, hint,
	maps_read, maps_write, maps_delete, layers_read, layers_write, layers_delete,
	geo_objects_read, geo_objects_write, geo_objects_delete, create_maps, all_maps,
	created_at, expires_at, last_used_at, revoked_at`

// scanMCPToken reads the columns of mcpTokenColumns, which flatten the grants.
func scanMCPToken(row pgx.CollectableRow) (MCPTokenRecord, error) {
	var (
		rec MCPTokenRecord
		g   = &rec.Grants
	)

	err := row.Scan(&rec.ID, &rec.Username, &rec.Name, &rec.TokenHash, &rec.Hint,
		&g.Maps.Read, &g.Maps.Write, &g.Maps.Delete, &g.Layers.Read, &g.Layers.Write, &g.Layers.Delete,
		&g.GeoObjects.Read, &g.GeoObjects.Write, &g.GeoObjects.Delete, &g.CreateMaps, &g.AllMaps,
		&rec.CreatedAt, &rec.ExpiresAt, &rec.LastUsedAt, &rec.RevokedAt)

	return rec, err
}

// MCPTokenSpec describes a token to issue. A nil ExpiresAt means until revoked.
type MCPTokenSpec struct {
	Name      string
	ExpiresAt *time.Time
	Grants    MCPTokenGrants
}

// CreateMCPToken returns the stored record and the token, which can't be
// retrieved again. It returns ErrUserNotFound, ErrMCPTokenMapNotFound or
// ErrTooManyMCPTokens. Whether username may see the granted maps is the
// caller's to check.
func (s *Store) CreateMCPToken(ctx context.Context, username string, spec MCPTokenSpec) (MCPTokenRecord, string, error) {
	token, err := newOpaqueToken(MCPTokenPrefix)
	if err != nil {
		return MCPTokenRecord{}, "", err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return MCPTokenRecord{}, "", fmt.Errorf("generate mcp token id: %w", err)
	}

	rec := MCPTokenRecord{
		ID:        id,
		Username:  username,
		Name:      spec.Name,
		TokenHash: hashOpaqueToken(token),
		Hint:      opaqueTokenHint(MCPTokenPrefix, token),
		Grants:    spec.Grants.normalized(),
		ExpiresAt: spec.ExpiresAt,
	}

	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		return createMCPTokenTx(ctx, tx, &rec)
	})
	if err != nil {
		return MCPTokenRecord{}, "", err
	}

	return rec, token, nil
}

func createMCPTokenTx(ctx context.Context, tx pgx.Tx, rec *MCPTokenRecord) error {
	// Lock the user's row so concurrent creations can't both pass the count
	// check.
	var locked string

	lockErr := tx.QueryRow(ctx, `SELECT username FROM users WHERE username = $1 FOR UPDATE`, rec.Username).Scan(&locked)
	if errors.Is(lockErr, pgx.ErrNoRows) {
		return ErrUserNotFound
	}

	if lockErr != nil {
		return fmt.Errorf("lock user: %w", lockErr)
	}

	var active int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM mcp_tokens WHERE `+activeMCPTokens+` AND username = $1`, rec.Username).
		Scan(&active); err != nil {
		return fmt.Errorf("count mcp tokens: %w", err)
	}

	if active >= MaxMCPTokensPerUser {
		return ErrTooManyMCPTokens
	}

	g := rec.Grants

	if err := tx.QueryRow(ctx, `
		INSERT INTO mcp_tokens (id, username, name, token_hash, hint,
			maps_read, maps_write, maps_delete, layers_read, layers_write, layers_delete,
			geo_objects_read, geo_objects_write, geo_objects_delete, create_maps, all_maps, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
		RETURNING created_at
	`, rec.ID, rec.Username, rec.Name, rec.TokenHash, rec.Hint,
		g.Maps.Read, g.Maps.Write, g.Maps.Delete, g.Layers.Read, g.Layers.Write, g.Layers.Delete,
		g.GeoObjects.Read, g.GeoObjects.Write, g.GeoObjects.Delete, g.CreateMaps, g.AllMaps, rec.ExpiresAt).
		Scan(&rec.CreatedAt); err != nil {
		return fmt.Errorf("create mcp token: %w", err)
	}

	if len(g.MapIDs) == 0 {
		return nil
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO mcp_token_maps (token_id, map_uuid) SELECT $1, unnest($2::uuid[])
	`, rec.ID, g.MapIDs); err != nil {
		if isPgErrCode(err, "23503") {
			return ErrMCPTokenMapNotFound
		}

		return fmt.Errorf("create mcp token maps: %w", err)
	}

	return nil
}

// activeMCPTokens is the WHERE condition matching tokens that still
// authenticate: neither revoked nor expired.
//
//nolint:gosec // G101: a SQL condition, not a credential
const activeMCPTokens = "revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())"

// ListMCPTokens returns username's active MCP tokens, newest first.
func (s *Store) ListMCPTokens(ctx context.Context, username string) ([]MCPTokenRecord, error) {
	rows, err := s.db.Query(ctx, `
		SELECT `+mcpTokenColumns+` FROM mcp_tokens WHERE `+activeMCPTokens+` AND username = $1 ORDER BY created_at DESC
	`, username)
	if err != nil {
		return nil, fmt.Errorf("list mcp tokens: %w", err)
	}

	tokens, err := pgx.CollectRows(rows, scanMCPToken)
	if err != nil {
		return nil, fmt.Errorf("list mcp tokens: %w", err)
	}

	ids := make([]uuid.UUID, len(tokens))
	for i, t := range tokens {
		ids[i] = t.ID
	}

	maps, err := s.mcpTokenMaps(ctx, ids)
	if err != nil {
		return nil, err
	}

	for i := range tokens {
		tokens[i].Grants.MapIDs = append([]uuid.UUID{}, maps[tokens[i].ID]...)
	}

	return tokens, nil
}

// mcpTokenMaps omits tokens without maps.
func (s *Store) mcpTokenMaps(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	byToken := map[uuid.UUID][]uuid.UUID{}
	if len(ids) == 0 {
		return byToken, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT token_id, map_uuid FROM mcp_token_maps WHERE token_id = ANY($1) ORDER BY token_id, map_uuid
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list mcp token maps: %w", err)
	}

	var tokenID, mapID uuid.UUID

	_, err = pgx.ForEachRow(rows, []any{&tokenID, &mapID}, func() error {
		byToken[tokenID] = append(byToken[tokenID], mapID)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list mcp token maps: %w", err)
	}

	return byToken, nil
}

// RevokeMCPToken stops the token working at once, or returns
// ErrMCPTokenNotFound.
func (s *Store) RevokeMCPToken(ctx context.Context, username string, id uuid.UUID) error {
	hashes, err := queryColumn[string](ctx, s.db, `
		UPDATE mcp_tokens SET revoked_at = now()
		WHERE id = $1 AND username = $2 AND revoked_at IS NULL
		RETURNING token_hash
	`, id, username)
	if err != nil {
		return fmt.Errorf("revoke mcp token: %w", err)
	}

	if len(hashes) == 0 {
		return ErrMCPTokenNotFound
	}

	for _, h := range hashes {
		s.mcpTokenCache.invalidate(h)
	}

	return nil
}

// AddMCPTokenMap lets a token limited to a map list work with a map it just
// created or copied. It returns ErrMCPTokenNotFound for an inactive token or
// one with AllMaps set, and ErrMCPTokenMapNotFound for an unknown map.
func (s *Store) AddMCPTokenMap(ctx context.Context, tokenID, mapID uuid.UUID) error {
	// A data-modifying CTE runs whether or not the outer query reads it.
	hashes, err := queryColumn[string](ctx, s.db, `
		WITH token AS (
			SELECT id, token_hash FROM mcp_tokens
			WHERE id = $1 AND NOT all_maps AND `+activeMCPTokens+`
		), added AS (
			INSERT INTO mcp_token_maps (token_id, map_uuid)
			SELECT id, $2 FROM token
			ON CONFLICT DO NOTHING
		)
		SELECT token_hash FROM token
	`, tokenID, mapID)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return ErrMCPTokenMapNotFound
		}

		return fmt.Errorf("add mcp token map: %w", err)
	}

	if len(hashes) == 0 {
		return ErrMCPTokenNotFound
	}

	for _, h := range hashes {
		s.mcpTokenCache.invalidate(h)
	}

	return nil
}

// ResolvedMCPToken is who an MCP token authenticates as, and what it may do.
type ResolvedMCPToken struct {
	ID       uuid.UUID
	Username string
	Grants   MCPTokenGrants
}

type resolvedMCPToken struct {
	token     ResolvedMCPToken
	expiresAt *time.Time
}

// ResolveMCPToken returns ErrInvalidMCPToken for a malformed, unknown, revoked
// or expired token. Results are cached, since this runs on every MCP request:
// revoking or adding a map drops the entry at once, a deleted user's tokens
// stop within cacheTTL. last_used_at is refreshed on cache misses only.
func (s *Store) ResolveMCPToken(ctx context.Context, token string) (ResolvedMCPToken, error) {
	if !strings.HasPrefix(token, MCPTokenPrefix) {
		return ResolvedMCPToken{}, ErrInvalidMCPToken
	}

	hash := hashOpaqueToken(token)

	if v, ok := s.mcpTokenCache.get(hash); ok {
		if v.expiresAt != nil && !time.Now().Before(*v.expiresAt) {
			return ResolvedMCPToken{}, ErrInvalidMCPToken
		}

		return v.token.clone(), nil
	}

	rows, err := s.db.Query(ctx, `SELECT `+mcpTokenColumns+` FROM mcp_tokens WHERE token_hash = $1 AND `+activeMCPTokens, hash)
	if err != nil {
		return ResolvedMCPToken{}, fmt.Errorf("resolve mcp token: %w", err)
	}

	rec, err := pgx.CollectOneRow(rows, scanMCPToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResolvedMCPToken{}, ErrInvalidMCPToken
	}

	if err != nil {
		return ResolvedMCPToken{}, fmt.Errorf("resolve mcp token: %w", err)
	}

	maps, err := s.mcpTokenMaps(ctx, []uuid.UUID{rec.ID})
	if err != nil {
		return ResolvedMCPToken{}, err
	}

	rec.Grants.MapIDs = append([]uuid.UUID{}, maps[rec.ID]...)
	resolved := ResolvedMCPToken{ID: rec.ID, Username: rec.Username, Grants: rec.Grants}

	s.mcpTokenCache.set(hash, resolvedMCPToken{token: resolved, expiresAt: rec.ExpiresAt})
	s.touchMCPTokenLastUsed(ctx, rec.ID)

	return resolved.clone(), nil
}

// clone keeps callers from changing a cached entry through the map list.
func (t ResolvedMCPToken) clone() ResolvedMCPToken {
	t.Grants.MapIDs = slices.Clone(t.Grants.MapIDs)
	return t
}

// touchMCPTokenLastUsed only logs a failure: it's observability and must never
// fail a request.
func (s *Store) touchMCPTokenLastUsed(ctx context.Context, id uuid.UUID) {
	if _, err := s.db.Exec(ctx, `UPDATE mcp_tokens SET last_used_at = now() WHERE id = $1`, id); err != nil {
		slog.Warn("failed to touch mcp token last_used_at", "mcp_token_id", id, "error", err)
	}
}
