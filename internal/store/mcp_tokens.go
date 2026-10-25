package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha3"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// MCPTokenPrefix lets /mcp tell an MCP token from a JWT without a lookup, and
// lets secret scanners recognize a leaked one.
const MCPTokenPrefix = "tsmcp_"

const (
	mcpTokenBytes = 32
	// mcpTokenHintLen trailing characters stay in clear so owners can tell
	// their tokens apart.
	mcpTokenHintLen = 4
	// MaxMCPTokensPerUser keeps a script stuck in a loop from filling the
	// table.
	MaxMCPTokensPerUser = 25
)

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
	Read   bool `json:"read"   gorm:"column:read;not null;default:false"`
	Write  bool `json:"write"  gorm:"column:write;not null;default:false"`
	Delete bool `json:"delete" gorm:"column:delete;not null;default:false"`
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
	Maps       MCPTokenAccess `json:"maps"       gorm:"embedded;embeddedPrefix:maps_"`
	Layers     MCPTokenAccess `json:"layers"     gorm:"embedded;embeddedPrefix:layers_"`
	GeoObjects MCPTokenAccess `json:"geoObjects" gorm:"embedded;embeddedPrefix:geo_objects_"`
	CreateMaps bool           `json:"createMaps" gorm:"column:create_maps;not null;default:false"`
	AllMaps    bool           `json:"allMaps"    gorm:"column:all_maps;not null;default:false"`
	// MapIDs lives in mcp_token_maps. It is empty when AllMaps is set.
	MapIDs []uuid.UUID `json:"mapIds" gorm:"-"`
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
	ID        uuid.UUID `json:"id"        gorm:"column:id;type:uuid;primaryKey"`
	Username  string    `json:"username"  gorm:"column:username;not null"`
	Name      string    `json:"name"      gorm:"column:name;not null;default:''"`
	TokenHash string    `json:"-"         gorm:"column:token_hash;not null;uniqueIndex:idx_mcp_tokens_token_hash"`
	// Hint (e.g. "tsmcp_…a1B2") recognizes a token without allowing its use.
	Hint       string         `json:"hint"                 gorm:"column:hint;not null;default:''"`
	Grants     MCPTokenGrants `json:"grants"               gorm:"embedded"`
	CreatedAt  time.Time      `json:"createdAt"            gorm:"column:created_at;not null;default:now()"`
	ExpiresAt  *time.Time     `json:"expiresAt,omitempty"  gorm:"column:expires_at"`
	LastUsedAt *time.Time     `json:"lastUsedAt,omitempty" gorm:"column:last_used_at"`
	RevokedAt  *time.Time     `json:"-"                    gorm:"column:revoked_at"`
}

// TableName implements the gorm.Tabler interface.
func (MCPTokenRecord) TableName() string { return "mcp_tokens" }

type mcpTokenMapModel struct {
	TokenID uuid.UUID `gorm:"column:token_id;type:uuid;primaryKey"`
	MapUUID uuid.UUID `gorm:"column:map_uuid;type:uuid;primaryKey"`
}

// TableName implements the gorm.Tabler interface.
func (mcpTokenMapModel) TableName() string { return "mcp_token_maps" }

// MCPTokenSpec describes a token to issue. A nil ExpiresAt means until revoked.
type MCPTokenSpec struct {
	Name      string
	ExpiresAt *time.Time
	Grants    MCPTokenGrants
}

func newMCPTokenValue() (string, error) {
	buf := make([]byte, mcpTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate mcp token: %w", err)
	}

	return MCPTokenPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// A fast hash is enough for 256 random bits, and it allows exact-match lookup.
func hashMCPToken(token string) string {
	sum := sha3.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func mcpTokenHint(token string) string {
	return MCPTokenPrefix + "…" + token[len(token)-mcpTokenHintLen:]
}

// CreateMCPToken returns the stored record and the token, which can't be
// retrieved again. It returns ErrUserNotFound, ErrMCPTokenMapNotFound or
// ErrTooManyMCPTokens. Whether username may see the granted maps is the
// caller's to check.
func (s *Store) CreateMCPToken(ctx context.Context, username string, spec MCPTokenSpec) (MCPTokenRecord, string, error) {
	token, err := newMCPTokenValue()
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
		TokenHash: hashMCPToken(token),
		Hint:      mcpTokenHint(token),
		Grants:    spec.Grants.normalized(),
		ExpiresAt: spec.ExpiresAt,
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return createMCPTokenTx(tx, &rec)
	})
	if err != nil {
		return MCPTokenRecord{}, "", err
	}

	return rec, token, nil
}

func createMCPTokenTx(tx *gorm.DB, rec *MCPTokenRecord) error {
	// Lock the user's row so concurrent creations can't both pass the count
	// check.
	var locked string

	lockErr := tx.Raw(`SELECT username FROM users WHERE username = ? FOR UPDATE`, rec.Username).Row().Scan(&locked)
	if errors.Is(lockErr, sql.ErrNoRows) {
		return ErrUserNotFound
	}

	if lockErr != nil {
		return fmt.Errorf("lock user: %w", lockErr)
	}

	var active int64
	if err := tx.Model(&MCPTokenRecord{}).Where(activeMCPTokens+" AND username = ?", rec.Username).Count(&active).Error; err != nil {
		return fmt.Errorf("count mcp tokens: %w", err)
	}

	if active >= MaxMCPTokensPerUser {
		return ErrTooManyMCPTokens
	}

	if err := tx.Create(rec).Error; err != nil {
		return fmt.Errorf("create mcp token: %w", err)
	}

	if len(rec.Grants.MapIDs) == 0 {
		return nil
	}

	rows := make([]mcpTokenMapModel, len(rec.Grants.MapIDs))
	for i, mapID := range rec.Grants.MapIDs {
		rows[i] = mcpTokenMapModel{TokenID: rec.ID, MapUUID: mapID}
	}

	if err := tx.Create(&rows).Error; err != nil {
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
	tokens := []MCPTokenRecord{}

	err := s.db.WithContext(ctx).
		Where(activeMCPTokens+" AND username = ?", username).
		Order("created_at DESC").
		Find(&tokens).Error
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

	var rows []mcpTokenMapModel

	err := s.db.WithContext(ctx).
		Where("token_id IN ?", ids).
		Order("token_id, map_uuid").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list mcp token maps: %w", err)
	}

	for _, r := range rows {
		byToken[r.TokenID] = append(byToken[r.TokenID], r.MapUUID)
	}

	return byToken, nil
}

// RevokeMCPToken stops the token working at once, or returns
// ErrMCPTokenNotFound.
func (s *Store) RevokeMCPToken(ctx context.Context, username string, id uuid.UUID) error {
	var hashes []string

	res := s.db.WithContext(ctx).Raw(`
		UPDATE mcp_tokens SET revoked_at = now()
		WHERE id = ? AND username = ? AND revoked_at IS NULL
		RETURNING token_hash
	`, id, username).Scan(&hashes)
	if res.Error != nil {
		return fmt.Errorf("revoke mcp token: %w", res.Error)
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
	var hashes []string

	// A data-modifying CTE runs whether or not the outer query reads it.
	err := s.db.WithContext(ctx).Raw(`
		WITH token AS (
			SELECT id, token_hash FROM mcp_tokens
			WHERE id = ? AND NOT all_maps AND `+activeMCPTokens+`
		), added AS (
			INSERT INTO mcp_token_maps (token_id, map_uuid)
			SELECT id, ? FROM token
			ON CONFLICT DO NOTHING
		)
		SELECT token_hash FROM token
	`, tokenID, mapID).Scan(&hashes).Error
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

	hash := hashMCPToken(token)

	if v, ok := s.mcpTokenCache.get(hash); ok {
		if v.expiresAt != nil && !time.Now().Before(*v.expiresAt) {
			return ResolvedMCPToken{}, ErrInvalidMCPToken
		}

		return v.token.clone(), nil
	}

	var rec MCPTokenRecord

	err := s.db.WithContext(ctx).Where("token_hash = ? AND "+activeMCPTokens, hash).Take(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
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
	if err := s.db.WithContext(ctx).Exec(`UPDATE mcp_tokens SET last_used_at = now() WHERE id = ?`, id).Error; err != nil {
		slog.Warn("failed to touch mcp token last_used_at", "mcp_token_id", id, "error", err)
	}
}

// revokeUngrantedMCPTokens revokes tokens issued before tokens carried grants:
// they could read everything, which no grant matches now. It runs before
// AutoMigrate adds the grant columns and does nothing once they exist.
func revokeUngrantedMCPTokens(db *gorm.DB) error {
	migrator := db.Migrator()
	if !migrator.HasTable("mcp_tokens") || migrator.HasColumn("mcp_tokens", "all_maps") {
		return nil
	}

	if err := db.Exec(`UPDATE mcp_tokens SET revoked_at = now() WHERE revoked_at IS NULL`).Error; err != nil {
		return fmt.Errorf("revoke mcp tokens without grants: %w", err)
	}

	return nil
}
