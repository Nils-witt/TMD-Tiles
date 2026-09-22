package store

import (
	"context"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// geoObjectGroupMemberModel is the GORM-mapped form of one row in
// geo_object_group_members: one geo object's membership in one group of its
// own map version. There's no public record type for it since membership is
// never read back as a standalone entity — it's always attached to the geo
// object it belongs to (see GeoObjectRecord.Groups). MapUUID/Version are
// stored redundantly here (derivable from the geo object they belong to)
// only so fk_geo_object_group_members_group, a composite foreign key
// against geo_object_groups' composite primary key, can be expressed at all
// (see store.go's foreignKeys, and geo_objects/map_version_layers for the
// same pattern against map_versions).
type geoObjectGroupMemberModel struct {
	GeoObjectUUID uuid.UUID `gorm:"column:geo_object_uuid;type:uuid;primaryKey"`
	GroupName     string    `gorm:"column:group_name;primaryKey"`
	MapUUID       uuid.UUID `gorm:"column:map_uuid;type:uuid;not null"`
	Version       string    `gorm:"column:version;not null"`
}

// TableName implements the gorm.Tabler interface.
func (geoObjectGroupMemberModel) TableName() string { return "geo_object_group_members" }

// geoObjectGroupNames returns id's group memberships, sorted by name, via db
// (either s.db or a transaction, so callers already inside one can reuse
// it).
func geoObjectGroupNames(ctx context.Context, db *gorm.DB, id uuid.UUID) ([]string, error) {
	var names []string

	err := db.WithContext(ctx).Model(&geoObjectGroupMemberModel{}).
		Where("geo_object_uuid = ?", id).
		Order("group_name ASC").
		Pluck("group_name", &names).Error
	if err != nil {
		return nil, fmt.Errorf("list geo object groups: %w", err)
	}

	return names, nil
}

// geoObjectGroupsByObject returns the group memberships of every geo object
// of mapID's version, keyed by geo object uuid and sorted by name — one
// extra query for ListGeoObjects to attach to its whole result, instead of
// one per object.
func geoObjectGroupsByObject(ctx context.Context, db *gorm.DB, mapID uuid.UUID, version string) (map[uuid.UUID][]string, error) {
	var rows []geoObjectGroupMemberModel

	err := db.WithContext(ctx).
		Where("map_uuid = ? AND version = ?", mapID, version).
		Order("group_name ASC").
		Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list geo object groups: %w", err)
	}

	out := make(map[uuid.UUID][]string, len(rows))
	for _, r := range rows {
		out[r.GeoObjectUUID] = append(out[r.GeoObjectUUID], r.GroupName)
	}

	return out, nil
}

// replaceGeoObjectGroups fully replaces id's group membership with names,
// inside tx: a create or update of a geo object always states its complete
// group membership, same as every other field on the record. It returns
// ErrGeoObjectGroupInvalid if any of names isn't an existing group of
// mapID's version.
func replaceGeoObjectGroups(tx *gorm.DB, mapID uuid.UUID, version string, id uuid.UUID, names []string) error {
	if err := tx.Where("geo_object_uuid = ?", id).Delete(&geoObjectGroupMemberModel{}).Error; err != nil {
		return fmt.Errorf("clear geo object groups: %w", err)
	}

	for _, name := range dedupSortedStrings(names) {
		m := geoObjectGroupMemberModel{GeoObjectUUID: id, GroupName: name, MapUUID: mapID, Version: version}

		if err := tx.Create(&m).Error; err != nil {
			if isPgErrCode(err, "23503") {
				return ErrGeoObjectGroupInvalid
			}

			return fmt.Errorf("set geo object group %q: %w", name, err)
		}
	}

	return nil
}

// dedupSortedStrings returns in with blanks and duplicates removed, sorted —
// used both to normalize a geo object's requested group membership before
// writing it and to shape GeoObjectRecord.Groups on the record handed back
// to the caller right after.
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
