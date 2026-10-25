package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrAPIKeyScopeInvalid reports a scope naming a map that doesn't exist.
var ErrAPIKeyScopeInvalid = errors.New("map does not exist")

// stringArray maps a Postgres TEXT[] column, hand-rolled to avoid depending on
// github.com/lib/pq for the schema's only array column.
type stringArray []string

// Scan parses a Postgres array literal like `{a,"b,c",d}`. NULL scans as nil.
func (a *stringArray) Scan(src any) error {
	if src == nil {
		*a = nil
		return nil
	}

	var s string

	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("stringArray: unsupported scan type %T", src)
	}

	s = strings.TrimPrefix(strings.TrimSuffix(s, "}"), "{")
	if s == "" {
		*a = stringArray{}
		return nil
	}

	var (
		out     stringArray
		cur     strings.Builder
		quoted  bool
		escaped bool
	)

	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)

			escaped = false
		case r == '\\' && quoted:
			escaped = true
		case r == '"':
			quoted = !quoted
		case r == ',' && !quoted:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}

	out = append(out, cur.String())
	*a = out

	return nil
}

// Value produces a Postgres array literal; nil becomes NULL.
func (a stringArray) Value() (driver.Value, error) {
	if a == nil {
		return nil, nil
	}

	var b strings.Builder

	b.WriteByte('{')

	for i, s := range a {
		if i > 0 {
			b.WriteByte(',')
		}

		b.WriteByte('"')

		for _, r := range s {
			if r == '"' || r == '\\' {
				b.WriteByte('\\')
			}

			b.WriteRune(r)
		}

		b.WriteByte('"')
	}

	b.WriteByte('}')

	return b.String(), nil
}

type apiKeyScopeModel struct {
	APIKeyID  uuid.UUID   `gorm:"column:api_key_id;type:uuid;primaryKey"`
	MapUUID   uuid.UUID   `gorm:"column:map_uuid;type:uuid;primaryKey"`
	Versions  stringArray `gorm:"column:versions;type:text[]"`
	GrantedAt time.Time   `gorm:"column:granted_at;not null;default:now()"`
}

func (apiKeyScopeModel) TableName() string { return "api_key_scopes" }

// APIKeyScopeRecord is one map in an API key's scope. Empty Versions means
// every version.
type APIKeyScopeRecord struct {
	MapUUID   uuid.UUID `json:"mapUuid"`
	Versions  []string  `json:"versions,omitempty"`
	GrantedAt time.Time `json:"grantedAt"`
}

// apiKeyScopeEntry is only cached for keys whose scoped flag is true.
type apiKeyScopeEntry struct {
	inScope  bool
	versions []string // empty = every version of this map is allowed
}

// SetAPIKeyScope adds mapUUID to the scope of username's key, limited to
// versions (empty: every version), and marks the key as scoped. It returns
// ErrAPIKeyNotFound for a revoked or foreign key and ErrAPIKeyScopeInvalid for
// an unknown map.
func (s *Store) SetAPIKeyScope(ctx context.Context, username string, apiKeyID, mapUUID uuid.UUID, versions []string) (APIKeyScopeRecord, error) {
	rec := APIKeyScopeRecord{MapUUID: mapUUID, Versions: versions}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&APIKeyRecord{}).
			Where("id = ? AND username = ? AND revoked_at IS NULL", apiKeyID, username).
			Update("scoped", true)
		if res.Error != nil {
			return res.Error
		}

		if res.RowsAffected == 0 {
			return ErrAPIKeyNotFound
		}

		return tx.Raw(`
			INSERT INTO api_key_scopes (api_key_id, map_uuid, versions)
			VALUES (?, ?, ?)
			ON CONFLICT (api_key_id, map_uuid) DO UPDATE SET versions = ?, granted_at = now()
			RETURNING granted_at
		`, apiKeyID, mapUUID, stringArray(versions), stringArray(versions)).Row().Scan(&rec.GrantedAt)
	})
	if err != nil {
		if errors.Is(err, ErrAPIKeyNotFound) {
			return APIKeyScopeRecord{}, ErrAPIKeyNotFound
		}

		if isPgErrCode(err, "23503") {
			return APIKeyScopeRecord{}, ErrAPIKeyScopeInvalid
		}

		return APIKeyScopeRecord{}, fmt.Errorf("set api key scope: %w", err)
	}

	s.apiKeyCache.invalidate(apiKeyID)
	s.apiKeyScopeCache.invalidate(apiKeyScopeKey{apiKeyID: apiKeyID, mapUUID: mapUUID})

	return rec, nil
}

// DeleteAPIKeyScope leaves the key's scoped flag set, so removing a map only
// narrows access, never restores unrestricted access. It returns
// ErrAPIKeyNotFound for a foreign key or a missing entry.
func (s *Store) DeleteAPIKeyScope(ctx context.Context, username string, apiKeyID, mapUUID uuid.UUID) error {
	res := s.db.WithContext(ctx).
		Where("api_key_id = ? AND map_uuid = ? AND EXISTS (SELECT 1 FROM api_keys WHERE id = ? AND username = ? AND revoked_at IS NULL)",
			apiKeyID, mapUUID, apiKeyID, username).
		Delete(&apiKeyScopeModel{})
	if res.Error != nil {
		return fmt.Errorf("delete api key scope: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrAPIKeyNotFound
	}

	s.apiKeyScopeCache.invalidate(apiKeyScopeKey{apiKeyID: apiKeyID, mapUUID: mapUUID})

	return nil
}

// ClearAPIKeyScope removes every scope entry and resets the scoped flag,
// restoring unrestricted access. It returns ErrAPIKeyNotFound for a foreign
// key.
func (s *Store) ClearAPIKeyScope(ctx context.Context, username string, apiKeyID uuid.UUID) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&APIKeyRecord{}).
			Where("id = ? AND username = ? AND revoked_at IS NULL", apiKeyID, username).
			Update("scoped", false)
		if res.Error != nil {
			return res.Error
		}

		if res.RowsAffected == 0 {
			return ErrAPIKeyNotFound
		}

		return tx.Where("api_key_id = ?", apiKeyID).Delete(&apiKeyScopeModel{}).Error
	})
	if err != nil {
		return fmt.Errorf("clear api key scope: %w", err)
	}

	// Per-map entries are left to expire: resolveAPIKeyMapScope checks the
	// invalidated scoped flag first.
	s.apiKeyCache.invalidate(apiKeyID)

	return nil
}

// ListAPIKeyScopes returns an empty slice for a foreign key.
func (s *Store) ListAPIKeyScopes(ctx context.Context, username string, apiKeyID uuid.UUID) ([]APIKeyScopeRecord, error) {
	// Only the model's stringArray can scan the text[] column.
	var rows []apiKeyScopeModel

	err := s.db.WithContext(ctx).Table("api_key_scopes s").
		Joins("JOIN api_keys k ON k.id = s.api_key_id").
		Where("s.api_key_id = ? AND k.username = ?", apiKeyID, username).
		Order("s.granted_at ASC").
		Select("s.map_uuid, s.versions, s.granted_at").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list api key scopes: %w", err)
	}

	scopes := make([]APIKeyScopeRecord, len(rows))
	for i, r := range rows {
		scopes[i] = APIKeyScopeRecord{MapUUID: r.MapUUID, Versions: []string(r.Versions), GrantedAt: r.GrantedAt}
	}

	return scopes, nil
}

// resolveAPIKeyMapScope's entry is meaningless when scoped is false.
func (s *Store) resolveAPIKeyMapScope(ctx context.Context, apiKeyID, mapID uuid.UUID) (scoped bool, entry apiKeyScopeEntry, err error) {
	scoped, err = s.apiKeyScopedFlag(ctx, apiKeyID)
	if err != nil || !scoped {
		return scoped, apiKeyScopeEntry{}, err
	}

	key := apiKeyScopeKey{apiKeyID: apiKeyID, mapUUID: mapID}
	if e, ok := s.apiKeyScopeCache.get(key); ok {
		return true, e, nil
	}

	var versions stringArray

	err = s.db.WithContext(ctx).Raw(`SELECT versions FROM api_key_scopes WHERE api_key_id = ? AND map_uuid = ?`, apiKeyID, mapID).Row().Scan(&versions)
	if errors.Is(err, sql.ErrNoRows) {
		entry = apiKeyScopeEntry{inScope: false}
		s.apiKeyScopeCache.set(key, entry)

		return true, entry, nil
	}

	if err != nil {
		return true, apiKeyScopeEntry{}, fmt.Errorf("resolve api key map scope: %w", err)
	}

	entry = apiKeyScopeEntry{inScope: true, versions: []string(versions)}
	s.apiKeyScopeCache.set(key, entry)

	return true, entry, nil
}

// APIKeyCanAccessMap reports whether apiKeyID is unscoped or has mapID in its
// scope.
func (s *Store) APIKeyCanAccessMap(ctx context.Context, apiKeyID, mapID uuid.UUID) (bool, error) {
	scoped, entry, err := s.resolveAPIKeyMapScope(ctx, apiKeyID, mapID)
	if err != nil {
		return false, err
	}

	return !scoped || entry.inScope, nil
}

// APIKeyCanAccessMapVersion reports whether apiKeyID is unscoped, or has mapID
// in scope with no version whitelist or version in it.
func (s *Store) APIKeyCanAccessMapVersion(ctx context.Context, apiKeyID, mapID uuid.UUID, version string) (bool, error) {
	scoped, entry, err := s.resolveAPIKeyMapScope(ctx, apiKeyID, mapID)
	if err != nil {
		return false, err
	}

	if !scoped {
		return true, nil
	}

	if !entry.inScope {
		return false, nil
	}

	if len(entry.versions) == 0 {
		return true, nil
	}

	return slices.Contains(entry.versions, version), nil
}

// APIKeyScopedVersions returns apiKeyID's version whitelist for mapID.
// restricted is false when every version should be shown: the key is unscoped,
// mapID isn't in its scope, or the entry has no whitelist.
func (s *Store) APIKeyScopedVersions(ctx context.Context, apiKeyID, mapID uuid.UUID) (versions []string, restricted bool, err error) {
	scoped, entry, err := s.resolveAPIKeyMapScope(ctx, apiKeyID, mapID)
	if err != nil {
		return nil, false, err
	}

	if !scoped || !entry.inScope || len(entry.versions) == 0 {
		return nil, false, nil
	}

	return entry.versions, true, nil
}
