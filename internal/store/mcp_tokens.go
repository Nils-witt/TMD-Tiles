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
	"log"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// MCPTokenPrefix starts every MCP token. It lets the /mcp endpoint tell an
// MCP token from a JWT without a database lookup, and lets secret scanners
// recognize a leaked one.
const MCPTokenPrefix = "tsmcp_"

const (
	// mcpTokenBytes is how much crypto/rand entropy backs each MCP token.
	mcpTokenBytes = 32
	// mcpTokenHintLen is how many trailing characters of a token are kept
	// in clear, so its owner can tell their tokens apart.
	mcpTokenHintLen = 4
	// MaxMCPTokensPerUser caps the active MCP tokens a user may hold, so a
	// script stuck in a loop can't fill the table.
	MaxMCPTokensPerUser = 25
)

var (
	// ErrInvalidMCPToken is returned when an MCP token is unknown, revoked or expired.
	ErrInvalidMCPToken = errors.New("invalid, revoked or expired mcp token")
	// ErrMCPTokenNotFound is returned when looking up a specific token by id finds no row.
	ErrMCPTokenNotFound = errors.New("mcp token not found")
	// ErrTooManyMCPTokens is returned when a user already holds MaxMCPTokensPerUser active tokens.
	ErrTooManyMCPTokens = fmt.Errorf("a user may hold at most %d mcp tokens", MaxMCPTokensPerUser)
	// ErrMCPTokenMapNotFound is returned when a token's map list names a map that doesn't exist.
	ErrMCPTokenMapNotFound = errors.New("map does not exist")
)

// MCPTokenAccess is what an MCP token may do within one area of the API:
// see (Read), change (Write) and remove (Delete). Write and Delete each imply
// Read, since an agent has to find something before it can change or remove
// it; CreateMCPToken stores them that way (see MCPTokenGrants.normalized).
type MCPTokenAccess struct {
	Read   bool `json:"read"   gorm:"column:read;not null;default:false"`
	Write  bool `json:"write"  gorm:"column:write;not null;default:false"`
	Delete bool `json:"delete" gorm:"column:delete;not null;default:false"`
}

// normalized returns a with Read set if Write or Delete is.
func (a MCPTokenAccess) normalized() MCPTokenAccess {
	a.Read = a.Read || a.Write || a.Delete
	return a
}

// MCPTokenGrants is what an MCP token may do, on top of (never beyond) what
// its owner may do. The zero value grants nothing: every capability has to
// be granted explicitly when the token is created, and can't be changed
// afterwards, with one exception: a map the token itself creates or copies
// is added to MapIDs (see AddMCPTokenMap), so the token can go on working
// with it.
//
// The areas split the MCP tools as follows. Maps covers maps themselves,
// their versions, aliases and owner; Layers the GeoJSON layers of a
// version; GeoObjects the geo objects of a version and their groups.
// CreateMaps allows creating new maps and copying existing ones, which
// copying additionally needs read access to.
//
// Independently of the areas, a token only reaches the maps in MapIDs, or
// every map its owner can see if AllMaps is set.
type MCPTokenGrants struct {
	Maps       MCPTokenAccess `json:"maps"       gorm:"embedded;embeddedPrefix:maps_"`
	Layers     MCPTokenAccess `json:"layers"     gorm:"embedded;embeddedPrefix:layers_"`
	GeoObjects MCPTokenAccess `json:"geoObjects" gorm:"embedded;embeddedPrefix:geo_objects_"`
	CreateMaps bool           `json:"createMaps" gorm:"column:create_maps;not null;default:false"`
	AllMaps    bool           `json:"allMaps"    gorm:"column:all_maps;not null;default:false"`
	// MapIDs is stored in mcp_token_maps, not as a column. It is always
	// empty when AllMaps is set.
	MapIDs []uuid.UUID `json:"mapIds" gorm:"-"`
}

// MapAllowed reports whether g reaches mapID at all, regardless of area.
func (g MCPTokenGrants) MapAllowed(mapID uuid.UUID) bool {
	return g.AllMaps || slices.Contains(g.MapIDs, mapID)
}

// normalized returns g in the form it is stored in: Write and Delete imply
// Read, and MapIDs is sorted, free of duplicates, never nil, and empty when
// AllMaps makes it moot.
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

// MCPTokenRecord is the persisted (non-secret) form of an MCP token: a
// long-lived bearer token that authenticates its owner on the /mcp endpoint
// and nowhere else, limited to its Grants. Only the token's SHA3-256 digest
// is stored; the token itself is shown once, when it is created (see
// CreateMCPToken).
type MCPTokenRecord struct {
	ID        uuid.UUID `json:"id"        gorm:"column:id;type:uuid;primaryKey"`
	Username  string    `json:"username"  gorm:"column:username;not null"`
	Name      string    `json:"name"      gorm:"column:name;not null;default:''"`
	TokenHash string    `json:"-"         gorm:"column:token_hash;not null;uniqueIndex:idx_mcp_tokens_token_hash"`
	// Hint is the token's prefix and last few characters (e.g.
	// "tsmcp_…a1B2"): enough to recognize a token, never to use it.
	Hint       string         `json:"hint"                 gorm:"column:hint;not null;default:''"`
	Grants     MCPTokenGrants `json:"grants"               gorm:"embedded"`
	CreatedAt  time.Time      `json:"createdAt"            gorm:"column:created_at;not null;default:now()"`
	ExpiresAt  *time.Time     `json:"expiresAt,omitempty"  gorm:"column:expires_at"`
	LastUsedAt *time.Time     `json:"lastUsedAt,omitempty" gorm:"column:last_used_at"`
	RevokedAt  *time.Time     `json:"-"                    gorm:"column:revoked_at"`
}

// TableName implements the gorm.Tabler interface.
func (MCPTokenRecord) TableName() string { return "mcp_tokens" }

// mcpTokenMapModel is one map in an MCP token's MCPTokenGrants.MapIDs.
type mcpTokenMapModel struct {
	TokenID uuid.UUID `gorm:"column:token_id;type:uuid;primaryKey"`
	MapUUID uuid.UUID `gorm:"column:map_uuid;type:uuid;primaryKey"`
}

// TableName implements the gorm.Tabler interface.
func (mcpTokenMapModel) TableName() string { return "mcp_token_maps" }

// MCPTokenSpec is what CreateMCPToken issues: a token labeled Name, valid
// until ExpiresAt (nil: until revoked), limited to Grants.
type MCPTokenSpec struct {
	Name      string
	ExpiresAt *time.Time
	Grants    MCPTokenGrants
}

// newMCPTokenValue returns a fresh random MCP token.
func newMCPTokenValue() (string, error) {
	buf := make([]byte, mcpTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate mcp token: %w", err)
	}

	return MCPTokenPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// hashMCPToken returns the hex-encoded SHA3-256 digest of token, the only
// form of it that is stored. A fast hash is enough, as for refresh tokens
// (see hashRefreshToken): the input is 256 bits of random data, not a
// guessable password, and it has to support exact-match lookup.
func hashMCPToken(token string) string {
	sum := sha3.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// mcpTokenHint returns the displayable hint for token.
func mcpTokenHint(token string) string {
	return MCPTokenPrefix + "…" + token[len(token)-mcpTokenHintLen:]
}

// CreateMCPToken issues a new MCP token for username as described by spec.
// It returns the stored record, with its grants normalized (see
// MCPTokenGrants), and the token itself, which is not kept anywhere and
// can't be retrieved again. It returns ErrUserNotFound if username doesn't
// exist, ErrMCPTokenMapNotFound if a map in the grants doesn't, or
// ErrTooManyMCPTokens if they already hold MaxMCPTokensPerUser active
// tokens. Whether username may see the maps in the grants is the caller's
// to check.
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

// createMCPTokenTx inserts rec and its map list within tx, after checking
// its owner's token limit.
func createMCPTokenTx(tx *gorm.DB, rec *MCPTokenRecord) error {
	// Lock the user's row so two concurrent creations can't both pass the
	// count check below.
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

// ListMCPTokens returns username's active MCP tokens, most recently created
// first, with their grants. Revoked and expired tokens are left out: neither
// can be used again.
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

// mcpTokenMaps returns the map lists of the tokens in ids, keyed by token
// id, each sorted as MCPTokenGrants.normalized sorts it. A token without
// maps has no entry.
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

// RevokeMCPToken revokes id, if it belongs to username and isn't already
// revoked, and drops it from the resolution cache so it stops working at
// once. It returns ErrMCPTokenNotFound otherwise.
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

// AddMCPTokenMap adds mapID to the map list of tokenID, for a map the token
// has just created or copied: without it, a token limited to a list of maps
// couldn't touch the map it made. It is a no-op if mapID is already listed,
// and drops the token from the resolution cache so the next request sees
// the map. It returns ErrMCPTokenNotFound if tokenID is revoked, expired or
// unknown, or has AllMaps set (and so has no list to add to), and
// ErrMCPTokenMapNotFound if mapID doesn't exist.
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

// resolvedMCPToken is the cached result of resolving a token.
type resolvedMCPToken struct {
	token     ResolvedMCPToken
	expiresAt *time.Time
}

// ResolveMCPToken returns who token authenticates as and its grants. It
// returns ErrInvalidMCPToken if token is malformed, unknown, revoked or
// expired. Results are cached for cacheTTL, keyed by the token's hash, since
// this runs on every MCP request; a revocation through RevokeMCPToken or a
// map added through AddMCPTokenMap drops the entry at once, while a deleted
// user's tokens stop working within one TTL window, as their API keys do.
// last_used_at is refreshed on each cache miss, so at most once per TTL
// window per token.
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

// clone returns a copy of t that shares no memory with it, so a caller can't
// change a cached entry through the map list.
func (t ResolvedMCPToken) clone() ResolvedMCPToken {
	t.Grants.MapIDs = slices.Clone(t.Grants.MapIDs)
	return t
}

// touchMCPTokenLastUsed best-effort records that id was just used, logging
// rather than propagating a failure: it's observability, so it must never
// fail an authenticated request.
func (s *Store) touchMCPTokenLastUsed(ctx context.Context, id uuid.UUID) {
	if err := s.db.WithContext(ctx).Exec(`UPDATE mcp_tokens SET last_used_at = now() WHERE id = ?`, id).Error; err != nil {
		log.Printf("touch mcp token last_used_at for %s: %v", id, err)
	}
}

// revokeUngrantedMCPTokens revokes every MCP token issued before tokens
// carried grants. Those tokens could read everything their owner could,
// which no longer matches any grant a token can be given (read access is
// now opt-in too), so rather than guess what each should keep, they stop
// working and their owners issue new ones. It runs before AutoMigrate adds
// the grant columns, and only does anything while mcp_tokens exists without
// them, so it is a no-op on every later startup.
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
