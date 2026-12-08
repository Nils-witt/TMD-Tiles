package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrAPIKeyScopeInvalid reports a scope naming a map that doesn't exist.
var ErrAPIKeyScopeInvalid = errors.New("map does not exist")

// APIKeyScopeRecord is one map in an API key's scope. Empty Versions means
// every version.
type APIKeyScopeRecord struct {
	MapUUID   uuid.UUID `json:"mapUuid" db:"map_uuid"`
	Versions  []string  `json:"versions,omitempty" db:"versions"`
	GrantedAt time.Time `json:"grantedAt" db:"granted_at"`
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

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE api_keys SET scoped = true WHERE id = $1 AND username = $2 AND revoked_at IS NULL
		`, apiKeyID, username)
		if err != nil {
			return err
		}

		if tag.RowsAffected() == 0 {
			return ErrAPIKeyNotFound
		}

		return tx.QueryRow(ctx, `
			INSERT INTO api_key_scopes (api_key_id, map_uuid, versions)
			VALUES ($1, $2, $3)
			ON CONFLICT (api_key_id, map_uuid) DO UPDATE SET versions = EXCLUDED.versions, granted_at = now()
			RETURNING granted_at
		`, apiKeyID, mapUUID, versions).Scan(&rec.GrantedAt)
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
	tag, err := s.db.Exec(ctx, `
		DELETE FROM api_key_scopes
		WHERE api_key_id = $1 AND map_uuid = $2
		  AND EXISTS (SELECT 1 FROM api_keys WHERE id = $1 AND username = $3 AND revoked_at IS NULL)
	`, apiKeyID, mapUUID, username)
	if err != nil {
		return fmt.Errorf("delete api key scope: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrAPIKeyNotFound
	}

	s.apiKeyScopeCache.invalidate(apiKeyScopeKey{apiKeyID: apiKeyID, mapUUID: mapUUID})

	return nil
}

// ClearAPIKeyScope removes every scope entry and resets the scoped flag,
// restoring unrestricted access. It returns ErrAPIKeyNotFound for a foreign
// key.
func (s *Store) ClearAPIKeyScope(ctx context.Context, username string, apiKeyID uuid.UUID) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE api_keys SET scoped = false WHERE id = $1 AND username = $2 AND revoked_at IS NULL
		`, apiKeyID, username)
		if err != nil {
			return err
		}

		if tag.RowsAffected() == 0 {
			return ErrAPIKeyNotFound
		}

		_, err = tx.Exec(ctx, `DELETE FROM api_key_scopes WHERE api_key_id = $1`, apiKeyID)

		return err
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
	scopes, err := queryAll[APIKeyScopeRecord](ctx, s.db, `
		SELECT s.map_uuid, s.versions, s.granted_at
		FROM api_key_scopes s
		JOIN api_keys k ON k.id = s.api_key_id
		WHERE s.api_key_id = $1 AND k.username = $2
		ORDER BY s.granted_at ASC
	`, apiKeyID, username)
	if err != nil {
		return nil, fmt.Errorf("list api key scopes: %w", err)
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

	var versions []string

	err = s.db.QueryRow(ctx, `SELECT versions FROM api_key_scopes WHERE api_key_id = $1 AND map_uuid = $2`, apiKeyID, mapID).Scan(&versions)
	if errors.Is(err, pgx.ErrNoRows) {
		entry = apiKeyScopeEntry{inScope: false}
		s.apiKeyScopeCache.set(key, entry)

		return true, entry, nil
	}

	if err != nil {
		return true, apiKeyScopeEntry{}, fmt.Errorf("resolve api key map scope: %w", err)
	}

	entry = apiKeyScopeEntry{inScope: true, versions: versions}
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
