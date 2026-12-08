package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ErrMapVersionAliasInvalid reports a map or version that doesn't exist.
var ErrMapVersionAliasInvalid = errors.New("map or version does not exist")

// ErrMapVersionAliasNotFound reports a missing alias.
var ErrMapVersionAliasNotFound = errors.New("alias not found")

type mapVersionAliasModel struct {
	MapUUID   uuid.UUID `gorm:"column:map_uuid;type:uuid;primaryKey"`
	Alias     string    `gorm:"column:alias;primaryKey"`
	Version   string    `gorm:"column:version;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null;default:now()"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null;default:now()"`
	CreatedBy string    `gorm:"column:created_by;not null"`
	UpdatedBy string    `gorm:"column:updated_by;not null"`
}

func (mapVersionAliasModel) TableName() string { return "map_version_aliases" }

// MapVersionAlias names a version (e.g. "stable" -> "7") so a {version} path
// segment can resolve to it.
type MapVersionAlias struct {
	Alias     string    `json:"alias"`
	Version   string    `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	CreatedBy string    `json:"createdBy"`
	UpdatedBy string    `json:"updatedBy"`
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

	err := s.db.WithContext(ctx).Raw(`SELECT version FROM map_version_aliases WHERE map_uuid = ? AND alias = ?`, mapID, alias).Row().Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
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
	aliases := []MapVersionAlias{}

	err := s.db.WithContext(ctx).Table("map_version_aliases").
		Where("map_uuid = ?", mapID).
		Order("alias ASC").
		Find(&aliases).Error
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

	err := s.db.WithContext(ctx).Raw(`
		INSERT INTO map_version_aliases (map_uuid, alias, version, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (map_uuid, alias)
		DO UPDATE SET version = ?, updated_by = ?, updated_at = now()
		RETURNING created_at, updated_at
	`, mapID, alias, version, actor, actor, version, actor).Row().Scan(&a.CreatedAt, &a.UpdatedAt)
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
	err := s.db.WithContext(ctx).
		Where("map_uuid = ? AND alias = ?", mapID, alias).
		Delete(&mapVersionAliasModel{}).Error
	if err != nil {
		return fmt.Errorf("delete map version alias: %w", err)
	}

	s.mapAliasCache.invalidate(mapAliasKey{mapID: mapID, alias: alias})

	return nil
}
