package store

import (
	"context"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// geoObjectGroupMemberModel stores MapUUID/Version redundantly so
// fk_geo_object_group_members_group can reference geo_object_groups' composite
// primary key (see foreignKeys).
type geoObjectGroupMemberModel struct {
	GeoObjectUUID uuid.UUID `gorm:"column:geo_object_uuid;type:uuid;primaryKey"`
	GroupName     string    `gorm:"column:group_name;primaryKey"`
	MapUUID       uuid.UUID `gorm:"column:map_uuid;type:uuid;not null"`
	Version       string    `gorm:"column:version;not null"`
}

func (geoObjectGroupMemberModel) TableName() string { return "geo_object_group_members" }

// geoObjectGroupNames takes db so callers inside a transaction can pass it.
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

// geoObjectGroupsByObject spares ListGeoObjects a query per object.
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

// replaceGeoObjectGroups returns ErrGeoObjectGroupInvalid if a name isn't a
// group of mapID's version.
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
