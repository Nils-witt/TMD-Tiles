package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// GetMapVersionBounds returns nil bounds if they haven't been computed, or
// ErrMapVersionNotFound.
func (s *Store) GetMapVersionBounds(ctx context.Context, id uuid.UUID, version string) (*domain.MapVersionBounds, error) {
	var bounds *domain.MapVersionBounds

	err := s.db.QueryRow(ctx, `SELECT bounds FROM map_versions WHERE map_uuid = $1 AND version = $2`, id, version).Scan(&bounds)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrMapVersionNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get map version bounds: %w", err)
	}

	return bounds, nil
}

// SetMapVersionBounds backfills versions recorded before bounds were stored. It
// returns ErrMapVersionNotFound.
func (s *Store) SetMapVersionBounds(ctx context.Context, id uuid.UUID, version string, bounds domain.MapVersionBounds) error {
	if s.readOnly {
		return nil
	}

	tag, err := s.db.Exec(ctx, `UPDATE map_versions SET bounds = $3 WHERE map_uuid = $1 AND version = $2`, id, version, bounds)
	if err != nil {
		return fmt.Errorf("set map version bounds: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return domain.ErrMapVersionNotFound
	}

	return nil
}

// ListMapVersionsWithoutBounds feeds the startup backfill.
func (s *Store) ListMapVersionsWithoutBounds(ctx context.Context) ([]domain.MapVersionRef, error) {
	refs, err := queryAll[domain.MapVersionRef](ctx, s.db, `
		SELECT map_uuid, version FROM map_versions WHERE bounds IS NULL ORDER BY map_uuid, version
	`)
	if err != nil {
		return nil, fmt.Errorf("list map versions without bounds: %w", err)
	}

	return refs, nil
}
