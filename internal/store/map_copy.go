package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrMapCopyStale is returned by CopyMap when one of the versions to copy no
// longer exists, i.e. it was deleted after the caller chose it.
var ErrMapCopyStale = errors.New("a version disappeared while copying the map")

// MapCopy describes one CopyMap call.
type MapCopy struct {
	// SourceID is the map to copy. The copy is always a plain, local map,
	// even if the source is mirrored from a sync remote.
	SourceID uuid.UUID
	// NewID is the copy's UUID. The caller picks it so it can put the
	// version files in place under it before the rows are inserted.
	NewID uuid.UUID
	// Name is the copy's name.
	Name string
	// Versions are the versions to copy, with their geo object groups, geo
	// objects (and their group membership), layers and the aliases pointing
	// at them. It is the caller's job to pass only versions the acting user
	// may see.
	Versions []string
	// Permissions copies the source's per-user and per-group grants too.
	Permissions bool
	// Actor creates and owns the copy.
	Actor string
}

// CopyMap creates a copy of m.SourceID as a new map owned by m.Actor, in one
// transaction. The copy keeps the source's visibility flags, and the chosen
// versions keep their numbers, timestamps and authors; its current version
// is the source's if that one is among them, and empty otherwise. Geo
// objects get new UUIDs. Grants get the actor and the current time as
// grantor and grant time. It returns ErrMapNotFound if the source doesn't
// exist, ErrUserNotFound if the actor doesn't, and ErrMapCopyStale if any of
// m.Versions is gone. It does not touch any files on disk.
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
		// every version the copy holds and above any number the source retired.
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

// copyStep is one INSERT ... SELECT of copyMapContents.
type copyStep struct {
	what string
	sql  string
	args []any
}

// copyMapContents copies m's versions and everything attached to them (geo
// object groups, geo objects and their group membership, layers, aliases)
// and, if asked, the source's grants, into the already-inserted copy
// m.NewID. The version rows go first: everything else references them. Geo
// object groups go before geo objects: their membership join rows FK-
// reference the groups by name (see copyGeoObjectsAndGroupMembers).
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

// copyGeoObjectsAndGroupMembers copies m's geo objects (assigning each a
// fresh UUID, as CopyMap documents) together with their geo object group
// membership, which is keyed by that UUID and must therefore be rewritten to
// match. The new UUIDs are UUIDv7s minted here rather than in SQL, since
// Postgres only gained uuidv7() in version 18; they are minted in the source
// rows' creation order so the copies sort the same way the originals do. The
// old-to-new mapping is passed in as two parallel arrays that unnest pairs
// back up, and a CTE carries it, so one statement can both insert the copied
// objects and, joining geo_object_group_members back against the old UUID,
// their membership under the new one. src is referenced twice (by the
// geo_objects insert and by the final membership insert) but, per Postgres's
// WITH semantics, is evaluated only once, so both see the same mapping; ins
// (the geo_objects insert) isn't referenced again but, being a
// data-modifying CTE, still runs to completion regardless.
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
