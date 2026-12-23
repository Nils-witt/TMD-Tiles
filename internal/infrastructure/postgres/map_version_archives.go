package postgres

import (
	"context"
	"fmt"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// ListMapVersionArchives returns the archive of every version, also of those
// not hashed yet: first what maps show now, then what aliases name, then the
// rest, the newest first.
func (s *Store) ListMapVersionArchives(ctx context.Context) ([]domain.MapVersionArchive, error) {
	archives, err := queryAll[domain.MapVersionArchive](ctx, s.db, `
		SELECT v.map_uuid, v.version, COALESCE(a.sha256, '') AS sha256, COALESCE(a.size, 0) AS size,
			COALESCE(a.modified_at, 'epoch') AS modified_at
		FROM map_versions v
		JOIN maps m ON m.uuid = v.map_uuid
		LEFT JOIN map_version_archives a ON a.map_uuid = v.map_uuid AND a.version = v.version
		ORDER BY m.current_version = v.version DESC,
			EXISTS (SELECT 1 FROM map_version_aliases l WHERE l.map_uuid = v.map_uuid AND l.version = v.version) DESC,
			v.created_at DESC, v.map_uuid
	`)
	if err != nil {
		return nil, fmt.Errorf("list map version archives: %w", err)
	}

	return archives, nil
}

// FindMapVersionArchives returns the archives with a digest: a copied map
// shares those of its versions.
func (s *Store) FindMapVersionArchives(ctx context.Context, sha256 string) ([]domain.MapVersionArchive, error) {
	archives, err := queryAll[domain.MapVersionArchive](ctx, s.db, `
		SELECT map_uuid, version, sha256, size, modified_at FROM map_version_archives WHERE sha256 = $1
	`, sha256)
	if err != nil {
		return nil, fmt.Errorf("find map version archives: %w", err)
	}

	return archives, nil
}

// SetMapVersionArchive records a hashed archive, unless its version was
// deleted meanwhile.
func (s *Store) SetMapVersionArchive(ctx context.Context, a domain.MapVersionArchive) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO map_version_archives (map_uuid, version, sha256, size, modified_at)
		SELECT map_uuid, version, $3, $4, $5 FROM map_versions WHERE map_uuid = $1 AND version = $2 FOR KEY SHARE
		ON CONFLICT (map_uuid, version) DO UPDATE
			SET sha256 = excluded.sha256, size = excluded.size, modified_at = excluded.modified_at
	`, a.MapUUID, a.Version, a.SHA256, a.Size, a.ModifiedAt)
	if err != nil {
		return fmt.Errorf("record map version archive: %w", err)
	}

	return nil
}
