package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrMapVersionAliasInvalid reports a map or version that doesn't exist.
var ErrMapVersionAliasInvalid = errors.New("map or version does not exist")

// ErrMapVersionAliasNotFound reports a missing alias.
var ErrMapVersionAliasNotFound = errors.New("alias not found")

// MapVersionAlias names a version (e.g. "stable" -> "7") so a {version} path
// segment can resolve to it.
type MapVersionAlias struct {
	Alias     string    `json:"alias" db:"alias"`
	Version   string    `json:"version" db:"version"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	UpdatedBy string    `json:"updatedBy" db:"updated_by"`
}

type mapAliasKey struct {
	mapID uuid.UUID
	alias string
}

// GetMapVersionAlias returns ErrMapVersionAliasNotFound for an unknown alias.
// It uses cacheTTL rather than the longer mapVersionTTL: moving an alias is a
// deliberate action where staleness works against the feature.
func (s *Store) GetMapVersionAlias(ctx context.Context, mapID uuid.UUID, alias string) (string, error) {
	key := mapAliasKey{mapID: mapID, alias: alias}
	if v, ok := s.mapAliasCache.get(key); ok {
		return v, nil
	}

	var version string

	err := s.db.QueryRow(ctx, `SELECT version FROM map_version_aliases WHERE map_uuid = $1 AND alias = $2`, mapID, alias).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrMapVersionAliasNotFound
	}

	if err != nil {
		return "", fmt.Errorf("get map version alias: %w", err)
	}

	s.mapAliasCache.set(key, version)

	return version, nil
}

// ListMapVersionAliases returns mapID's aliases in alphabetical order.
func (s *Store) ListMapVersionAliases(ctx context.Context, mapID uuid.UUID) ([]MapVersionAlias, error) {
	aliases, err := queryAll[MapVersionAlias](ctx, s.db, `
		SELECT alias, version, created_at, updated_at, created_by, updated_by
		FROM map_version_aliases WHERE map_uuid = $1 ORDER BY alias ASC
	`, mapID)
	if err != nil {
		return nil, fmt.Errorf("list map version aliases: %w", err)
	}

	return aliases, nil
}

// SetMapVersionAlias returns ErrMapVersionAliasInvalid for an unknown map or
// version. Callers must validate alias first (see validateAliasName in
// internal/delivery/http/handler).
func (s *Store) SetMapVersionAlias(ctx context.Context, mapID uuid.UUID, alias, version, actor string) (MapVersionAlias, error) {
	a := MapVersionAlias{Alias: alias, Version: version, CreatedBy: actor, UpdatedBy: actor}

	err := s.db.QueryRow(ctx, `
		INSERT INTO map_version_aliases (map_uuid, alias, version, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (map_uuid, alias)
		DO UPDATE SET version = EXCLUDED.version, updated_by = EXCLUDED.updated_by, updated_at = now()
		RETURNING created_at, updated_at
	`, mapID, alias, version, actor).Scan(&a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		if isPgErrCode(err, "23503") {
			return MapVersionAlias{}, ErrMapVersionAliasInvalid
		}

		return MapVersionAlias{}, fmt.Errorf("set map version alias: %w", err)
	}

	s.mapAliasCache.invalidate(mapAliasKey{mapID: mapID, alias: alias})

	return a, nil
}

// DeleteMapVersionAlias does nothing if alias doesn't exist.
func (s *Store) DeleteMapVersionAlias(ctx context.Context, mapID uuid.UUID, alias string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM map_version_aliases WHERE map_uuid = $1 AND alias = $2`, mapID, alias)
	if err != nil {
		return fmt.Errorf("delete map version alias: %w", err)
	}

	s.mapAliasCache.invalidate(mapAliasKey{mapID: mapID, alias: alias})

	return nil
}
