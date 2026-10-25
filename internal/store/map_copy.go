package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrMapCopyStale reports a version deleted after the caller chose it.
var ErrMapCopyStale = errors.New("a version disappeared while copying the map")

// MapCopy describes one CopyMap call.
type MapCopy struct {
	// The copy is always a local map, even if the source is synced.
	SourceID uuid.UUID
	// The caller picks NewID so it can put the version files in place before
	// the rows are inserted.
	NewID uuid.UUID
	Name  string
	// Versions are copied with everything attached to them. The caller must
	// pass only versions the actor may see.
	Versions []string
	// Permissions copies the per-user and per-group grants too.
	Permissions bool
	// Actor creates and owns the copy.
	Actor string
}

// CopyMap copies m.SourceID in one transaction, without touching files.
// Visibility flags, version numbers, timestamps and authors are kept; the
// current version only if it's among those copied. Geo objects get new UUIDs,
// and grants the actor and the current time. It returns ErrMapNotFound,
// ErrUserNotFound or ErrMapCopyStale.
func (s *Store) CopyMap(ctx context.Context, m MapCopy) (MapRecord, error) {
	ownerID, err := lookupUserID(ctx, s.db, m.Actor)
	if err != nil {
		return MapRecord{}, fmt.Errorf("copy map: %w", err)
	}

	var copied MapRecord

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		src, err := loadMapWithOwner(ctx, tx, m.SourceID)
		if err != nil {
			return err
		}

		current := ""

		for _, v := range m.Versions {
			if v == src.CurrentVersion {
				current = v
			}
		}

		// Uploads number themselves from last_version, so it must stay above
		// every copied version and every number the source retired.
		var lastVersion int

		err = tx.Raw(`
			SELECT GREATEST(
				?::int,
				COALESCE((SELECT MAX(version::int) FROM map_versions WHERE map_uuid = ? AND version IN ?), 0)
			)
		`, src.LastVersion, m.SourceID, m.Versions).Scan(&lastVersion).Error
		if err != nil {
			return fmt.Errorf("compute last version: %w", err)
		}

		record := MapRecord{
			UUID:             m.NewID,
			Name:             m.Name,
			Description:      src.Description,
			CurrentVersion:   current,
			LastVersion:      lastVersion,
			VisibleToAll:     src.VisibleToAll,
			AnonymousAllowed: src.AnonymousAllowed,
			CreatedBy:        m.Actor,
			UpdatedBy:        m.Actor,
			OwnerID:          ownerID,
		}
		if err := tx.Create(&record).Error; err != nil {
			return fmt.Errorf("create map copy: %w", err)
		}

		if err := copyMapContents(tx, m); err != nil {
			return err
		}

		copied, err = loadMapWithOwner(ctx, tx, m.NewID)

		return err
	})
	if err != nil {
		return MapRecord{}, err
	}

	return copied, nil
}

type copyStep struct {
	what string
	sql  string
	args []any
}

// copyMapContents inserts the version rows first, since everything references
// them, and geo object groups before geo objects, whose memberships reference
// the groups.
func copyMapContents(tx *gorm.DB, m MapCopy) error {
	res := tx.Exec(`
		INSERT INTO map_versions (map_uuid, version, created_at, created_by, bounds)
		SELECT ?, version, created_at, created_by, bounds
		FROM map_versions WHERE map_uuid = ? AND version IN ?
	`, m.NewID, m.SourceID, m.Versions)
	if res.Error != nil {
		return fmt.Errorf("copy map versions: %w", res.Error)
	}

	if int(res.RowsAffected) != len(m.Versions) {
		return ErrMapCopyStale
	}

	if err := tx.Exec(`
		INSERT INTO geo_object_groups (map_uuid, version, name, color, created_at, updated_at, created_by, updated_by)
		SELECT ?, version, name, color, created_at, updated_at, created_by, updated_by
		FROM geo_object_groups WHERE map_uuid = ? AND version IN ?
	`, m.NewID, m.SourceID, m.Versions).Error; err != nil {
		return fmt.Errorf("copy map geo object groups: %w", err)
	}

	if err := copyGeoObjectsAndGroupMembers(tx, m); err != nil {
		return err
	}

	steps := []copyStep{
		{
			"layers", `
			INSERT INTO map_version_layers (map_uuid, version, name, data, color, created_at, updated_at, created_by, updated_by)
			SELECT ?, version, name, data, color, created_at, updated_at, created_by, updated_by
			FROM map_version_layers WHERE map_uuid = ? AND version IN ?`,
			[]any{m.NewID, m.SourceID, m.Versions},
		},
		{
			"aliases", `
			INSERT INTO map_version_aliases (map_uuid, alias, version, created_at, updated_at, created_by, updated_by)
			SELECT ?, alias, version, created_at, updated_at, created_by, updated_by
			FROM map_version_aliases WHERE map_uuid = ? AND version IN ?`,
			[]any{m.NewID, m.SourceID, m.Versions},
		},
	}

	if m.Permissions {
		steps = append(steps,
			copyStep{
				"user grants", `
				INSERT INTO map_permissions (map_uuid, username, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions, granted_at, granted_by)
				SELECT ?, username, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions, now(), ?
				FROM map_permissions WHERE map_uuid = ?`,
				[]any{m.NewID, m.Actor, m.SourceID},
			},
			copyStep{
				"group grants", `
				INSERT INTO group_map_permissions (map_uuid, group_id, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions, granted_at, granted_by)
				SELECT ?, group_id, can_view, can_edit, can_delete, can_edit_geo_objects, can_delete_geo_objects, can_view_all_versions, now(), ?
				FROM group_map_permissions WHERE map_uuid = ?`,
				[]any{m.NewID, m.Actor, m.SourceID},
			},
		)
	}

	for _, step := range steps {
		if err := tx.Exec(step.sql, step.args...).Error; err != nil {
			return fmt.Errorf("copy map %s: %w", step.what, err)
		}
	}

	return nil
}

// copyGeoObjectsAndGroupMembers mints UUIDv7s in Go, since Postgres only gained
// uuidv7() in version 18, in the source rows' creation order so the copies sort
// the same way. The old-to-new mapping is passed as two parallel arrays
// unnested into a CTE, so one statement inserts the objects and their
// memberships. Postgres evaluates the src CTE once, so both inserts see the
// same mapping, and runs the data-modifying ins CTE even though nothing
// references it.
func copyGeoObjectsAndGroupMembers(tx *gorm.DB, m MapCopy) error {
	var oldIDs []string

	err := tx.Model(&GeoObjectRecord{}).
		Where("map_uuid = ? AND version IN ?", m.SourceID, m.Versions).
		Order("created_at, uuid").
		Pluck("uuid", &oldIDs).Error
	if err != nil {
		return fmt.Errorf("copy map geo objects: list source ids: %w", err)
	}

	if len(oldIDs) == 0 {
		return nil
	}

	newIDs := make(stringArray, len(oldIDs))
	for i := range newIDs {
		newIDs[i] = uuid.Must(uuid.NewV7()).String()
	}

	err = tx.Exec(`
		WITH src AS (
			SELECT
				g.uuid AS old_uuid, ids.new_uuid,
				g.version, g.name, g.external_id, g.latitude, g.longitude, g.street, g.housenumber,
				g.postcode, g.city, g.city_district, g.created_at, g.updated_at, g.created_by, g.updated_by
			FROM unnest(?::uuid[], ?::uuid[]) AS ids(old_uuid, new_uuid)
			JOIN geo_objects g ON g.uuid = ids.old_uuid
		),
		ins AS (
			INSERT INTO geo_objects (uuid, map_uuid, version, name, external_id, latitude, longitude, street, housenumber, postcode, city, city_district, created_at, updated_at, created_by, updated_by)
			SELECT new_uuid, ?, version, name, external_id, latitude, longitude, street, housenumber, postcode, city, city_district, created_at, updated_at, created_by, updated_by
			FROM src
		)
		INSERT INTO geo_object_group_members (geo_object_uuid, map_uuid, version, group_name)
		SELECT src.new_uuid, ?, src.version, gm.group_name
		FROM src
		JOIN geo_object_group_members gm ON gm.geo_object_uuid = src.old_uuid
	`, stringArray(oldIDs), newIDs, m.NewID, m.NewID).Error
	if err != nil {
		return fmt.Errorf("copy map geo objects: %w", err)
	}

	return nil
}
