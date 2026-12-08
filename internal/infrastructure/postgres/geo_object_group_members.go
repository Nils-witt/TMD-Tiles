package postgres

import (
	"context"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// geoObjectGroupNames takes q so callers inside a transaction can pass it.
func geoObjectGroupNames(ctx context.Context, q querier, id uuid.UUID) ([]string, error) {
	names, err := queryColumn[string](ctx, q, `
		SELECT group_name FROM geo_object_group_members WHERE geo_object_uuid = $1 ORDER BY group_name ASC
	`, id)
	if err != nil {
		return nil, fmt.Errorf("list geo object groups: %w", err)
	}

	return names, nil
}

// geoObjectGroupsByObject spares ListGeoObjects a query per object.
func geoObjectGroupsByObject(ctx context.Context, q querier, mapID uuid.UUID, version string) (map[uuid.UUID][]string, error) {
	rows, err := q.Query(ctx, `
		SELECT geo_object_uuid, group_name FROM geo_object_group_members
		WHERE map_uuid = $1 AND version = $2
		ORDER BY group_name ASC
	`, mapID, version)
	if err != nil {
		return nil, fmt.Errorf("list geo object groups: %w", err)
	}

	out := map[uuid.UUID][]string{}

	var (
		objectID uuid.UUID
		name     string
	)

	_, err = pgx.ForEachRow(rows, []any{&objectID, &name}, func() error {
		out[objectID] = append(out[objectID], name)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list geo object groups: %w", err)
	}

	return out, nil
}

// replaceGeoObjectGroups returns ErrGeoObjectGroupInvalid if a name isn't a
// group of mapID's version.
func replaceGeoObjectGroups(ctx context.Context, tx pgx.Tx, mapID uuid.UUID, version string, id uuid.UUID, names []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM geo_object_group_members WHERE geo_object_uuid = $1`, id); err != nil {
		return fmt.Errorf("clear geo object groups: %w", err)
	}

	for _, name := range dedupSortedStrings(names) {
		_, err := tx.Exec(ctx, `
			INSERT INTO geo_object_group_members (geo_object_uuid, group_name, map_uuid, version) VALUES ($1, $2, $3, $4)
		`, id, name, mapID, version)
		if err != nil {
			if isPgErrCode(err, "23503") {
				return domain.ErrGeoObjectGroupInvalid
			}

			return fmt.Errorf("set geo object group %q: %w", name, err)
		}
	}

	return nil
}

func dedupSortedStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))

	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}

		seen[s] = true

		out = append(out, s)
	}

	sort.Strings(out)

	return out
}
