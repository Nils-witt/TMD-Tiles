package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrMapNotFound reports a missing map.
var ErrMapNotFound = errors.New("map not found")

// ErrMapVersionNotFound reports a missing map version.
var ErrMapVersionNotFound = errors.New("map version not found")

// ErrMapVersionCurrent refuses deleting a map's current version.
var ErrMapVersionCurrent = errors.New("version is the map's current version")

// ErrMapVersionSynced refuses deleting a version of a synced map.
var ErrMapVersionSynced = errors.New("map is synced from a remote")

// MapRecord is a map.
type MapRecord struct {
	UUID           uuid.UUID `json:"uuid" gorm:"column:uuid;type:uuid;primaryKey"`
	Name           string    `json:"name" gorm:"column:name;not null"`
	Description    string    `json:"description" gorm:"column:description;not null;default:''"`
	CurrentVersion string    `json:"currentVersion" gorm:"column:current_version;not null;default:''"`
	// LastVersion includes deleted versions, so a number is never reused: tiles
	// are cached immutably for a year, so a reused number would keep showing
	// the deleted version's tiles.
	LastVersion      int  `json:"-" gorm:"column:last_version;not null;default:0"`
	VisibleToAll     bool `json:"visibleToAll" gorm:"column:visible_to_all;not null;default:false"`
	AnonymousAllowed bool `json:"anonymousAllowed" gorm:"column:anonymous_allowed;not null;default:false"`
	// AddressSyncEnabled pushes the current version's geo objects to the
	// configured address server (see package addresssync).
	AddressSyncEnabled bool      `json:"addressSyncEnabled" gorm:"column:address_sync_enabled;not null;default:false"`
	CreatedAt          time.Time `json:"createdAt" gorm:"column:created_at;not null;default:now()"`
	UpdatedAt          time.Time `json:"updatedAt" gorm:"column:updated_at;not null;default:now()"`
	CreatedBy          string    `json:"createdBy" gorm:"column:created_by;not null"`
	UpdatedBy          string    `json:"updatedBy" gorm:"column:updated_by;not null"`
	// OwnerID and SyncRemoteID are never written through GORM but must exist
	// for AutoMigrate to create the columns.
	OwnerID int64 `json:"-" gorm:"column:owner_id;not null"`
	// SyncRemoteID is nil for a local map. A synced map is read-only apart from
	// its permissions and owner, since every sync would overwrite other
	// changes.
	SyncRemoteID *uuid.UUID `json:"syncRemoteId,omitempty" gorm:"column:sync_remote_id;type:uuid"`
	// SyncRemoteName is scan-only, populated by mapOwnerJoin.
	SyncRemoteName string `json:"syncRemoteName,omitempty" gorm:"->;-:migration;column:sync_remote_name"`
	// Owner can do everything with the map regardless of grants. It starts out
	// as CreatedBy but can be transferred. It is scan-only: stored as owner_id
	// and read through mapOwnerJoin.
	Owner string `json:"owner" gorm:"->;column:owner"`
}

// TableName implements the gorm.Tabler interface.
func (MapRecord) TableName() string { return "maps" }

// mapOwnerJoin selects the owner's username as "owner" and the sync remote's
// name as "sync_remote_name". The latter is a subquery so sync_remotes columns
// can't make MapFilter's unqualified ones ambiguous.
func mapOwnerJoin(db *gorm.DB) *gorm.DB {
	return db.Joins("JOIN users owner_user ON owner_user.id = maps.owner_id").
		Select("maps.*, owner_user.username AS owner, " +
			"COALESCE((SELECT sr.name FROM sync_remotes sr WHERE sr.id = maps.sync_remote_id), '') AS sync_remote_name")
}

// loadMapWithOwner takes db so callers inside a transaction can pass it.
func loadMapWithOwner(ctx context.Context, db *gorm.DB, id uuid.UUID) (MapRecord, error) {
	var m MapRecord

	err := mapOwnerJoin(db.WithContext(ctx)).Where("maps.uuid = ?", id).Take(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return MapRecord{}, ErrMapNotFound
	}

	if err != nil {
		return MapRecord{}, fmt.Errorf("load map: %w", err)
	}

	return m, nil
}

func lookupUserID(ctx context.Context, db *gorm.DB, username string) (int64, error) {
	var id int64

	err := db.WithContext(ctx).Model(&UserRecord{}).Select("id").Where("username = ?", username).Take(&id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, ErrUserNotFound
	}

	if err != nil {
		return 0, fmt.Errorf("look up user %q: %w", username, err)
	}

	return id, nil
}

// NewMap holds the fields of a map for CreateMap.
type NewMap struct {
	Name             string
	Description      string
	CurrentVersion   string
	VisibleToAll     bool
	AnonymousAllowed bool
	// CreatedBy becomes the map's creator and owner.
	CreatedBy string
}

// CreateMap creates a map owned by nm.CreatedBy.
func (s *Store) CreateMap(ctx context.Context, nm NewMap) (MapRecord, error) {
	ownerID, err := lookupUserID(ctx, s.db, nm.CreatedBy)
	if err != nil {
		return MapRecord{}, fmt.Errorf("create map: %w", err)
	}

	m := MapRecord{
		UUID:             uuid.Must(uuid.NewV7()),
		Name:             nm.Name,
		Description:      nm.Description,
		CurrentVersion:   nm.CurrentVersion,
		VisibleToAll:     nm.VisibleToAll,
		AnonymousAllowed: nm.AnonymousAllowed,
		CreatedBy:        nm.CreatedBy,
		UpdatedBy:        nm.CreatedBy,
		OwnerID:          ownerID,
		Owner:            nm.CreatedBy,
	}

	if err := s.db.WithContext(ctx).Create(&m).Error; err != nil {
		return MapRecord{}, fmt.Errorf("create map: %w", err)
	}

	return m, nil
}

// MapFilter filters ListMaps; its zero value matches every map the caller
// may see.
type MapFilter struct {
	Name             string // substring, case-insensitive
	CreatedBy        string // exact match
	VisibleToAll     *bool
	AnonymousAllowed *bool
}

// Scope applies f's set filters as WHERE conditions.
func (f MapFilter) Scope() func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if f.Name != "" {
			db = db.Where("name ILIKE ?", "%"+f.Name+"%")
		}

		if f.CreatedBy != "" {
			db = db.Where("created_by = ?", f.CreatedBy)
		}

		if f.VisibleToAll != nil {
			db = db.Where("visible_to_all = ?", *f.VisibleToAll)
		}

		if f.AnonymousAllowed != nil {
			db = db.Where("anonymous_allowed = ?", *f.AnonymousAllowed)
		}

		return db
	}
}

// ListMaps returns the maps username may see: visible to all, owned, or granted
// directly or through a group. bypassVisibility (is_admin, can_edit or
// can_delete) returns every map.
func (s *Store) ListMaps(ctx context.Context, username string, bypassVisibility bool, filter MapFilter) ([]MapRecord, error) {
	maps := []MapRecord{}

	err := mapOwnerJoin(s.db.WithContext(ctx)).
		Where(`(? OR visible_to_all OR owner_user.username = ? OR EXISTS (
			SELECT 1 FROM map_permissions mp
			WHERE mp.map_uuid = maps.uuid AND mp.username = ?
			  AND (mp.can_view OR mp.can_edit OR mp.can_delete OR mp.can_edit_geo_objects OR mp.can_delete_geo_objects OR mp.can_view_all_versions)
		) OR EXISTS (
			SELECT 1 FROM group_map_permissions gmp
			JOIN group_members gm ON gm.group_id = gmp.group_id
			WHERE gmp.map_uuid = maps.uuid AND gm.username = ?
			  AND (gmp.can_view OR gmp.can_edit OR gmp.can_delete OR gmp.can_edit_geo_objects OR gmp.can_delete_geo_objects OR gmp.can_view_all_versions)
		))`, bypassVisibility, username, username, username).
		Scopes(filter.Scope()).
		Order("maps.created_at DESC").
		Find(&maps).Error
	if err != nil {
		return nil, fmt.Errorf("list maps: %w", err)
	}

	return maps, nil
}

// GetMap returns ErrMapNotFound if id doesn't exist. Results are cached, since
// every tile request and map route calls it.
func (s *Store) GetMap(ctx context.Context, id uuid.UUID) (MapRecord, error) {
	if m, ok := s.mapCache.get(id); ok {
		return m, nil
	}

	m, err := loadMapWithOwner(ctx, s.db, id)
	if err != nil {
		return MapRecord{}, err
	}

	s.mapCache.set(id, m)

	return m, nil
}

// GetCurrentVersion has its own cache, since resolving "current" only needs
// this field. It returns ErrMapNotFound.
func (s *Store) GetCurrentVersion(ctx context.Context, id uuid.UUID) (string, error) {
	if v, ok := s.currentVersionCache.get(id); ok {
		return v, nil
	}

	var version string

	err := s.db.WithContext(ctx).Model(&MapRecord{}).Select("current_version").Where("uuid = ?", id).Take(&version).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrMapNotFound
	}

	if err != nil {
		return "", fmt.Errorf("get current version: %w", err)
	}

	s.currentVersionCache.set(id, version)

	return version, nil
}

// MapUpdate holds the editable fields of a map for UpdateMap.
type MapUpdate struct {
	Name             string
	Description      string
	CurrentVersion   string
	VisibleToAll     bool
	AnonymousAllowed bool
	// AddressSyncEnabled is left unchanged when nil.
	AddressSyncEnabled *bool
	UpdatedBy          string
}

// UpdateMap returns ErrMapNotFound if id doesn't exist.
func (s *Store) UpdateMap(ctx context.Context, id uuid.UUID, u MapUpdate) (MapRecord, error) {
	columns := map[string]any{
		colName:             u.Name,
		"description":       u.Description,
		"current_version":   u.CurrentVersion,
		"visible_to_all":    u.VisibleToAll,
		"anonymous_allowed": u.AnonymousAllowed,
		colUpdatedBy:        u.UpdatedBy,
		colUpdatedAt:        gorm.Expr("now()"),
	}
	if u.AddressSyncEnabled != nil {
		columns["address_sync_enabled"] = *u.AddressSyncEnabled
	}

	res := s.db.WithContext(ctx).Model(&MapRecord{}).Where("uuid = ?", id).Updates(columns)
	if res.Error != nil {
		return MapRecord{}, fmt.Errorf("update map: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return MapRecord{}, ErrMapNotFound
	}

	s.mapCache.invalidate(id)
	s.currentVersionCache.invalidate(id)

	return loadMapWithOwner(ctx, s.db, id)
}

// UpdateMapOwner returns ErrMapNotFound or ErrUserNotFound.
func (s *Store) UpdateMapOwner(ctx context.Context, id uuid.UUID, newOwner string) (MapRecord, error) {
	ownerID, err := lookupUserID(ctx, s.db, newOwner)
	if err != nil {
		return MapRecord{}, err
	}

	res := s.db.WithContext(ctx).Model(&MapRecord{}).Where("uuid = ?", id).Update("owner_id", ownerID)
	if res.Error != nil {
		return MapRecord{}, fmt.Errorf("update map owner: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return MapRecord{}, ErrMapNotFound
	}

	s.mapCache.invalidate(id)

	return loadMapWithOwner(ctx, s.db, id)
}

// IncrementMapVersion records last_version+1 as a new version and the current
// one. Numbering from last_version, not current_version, means editing
// currentVersion can't make an upload reuse a version directory. The map row
// lock serializes concurrent uploads. bounds is nil if the upload had no tiles.
func (s *Store) IncrementMapVersion(ctx context.Context, id uuid.UUID, updatedBy string, bounds *MapVersionBounds) (MapRecord, error) {
	var m MapRecord

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var exists bool

		err := tx.Raw(`SELECT true FROM maps WHERE uuid = ? FOR UPDATE`, id).Scan(&exists).Error
		if err != nil {
			return fmt.Errorf("lock map: %w", err)
		}

		if !exists {
			return ErrMapNotFound
		}

		var lastVersion int

		if err := tx.Raw(`
			SELECT GREATEST(
				COALESCE(MAX(version::int), 0),
				(SELECT last_version FROM maps WHERE uuid = ?)
			) FROM map_versions WHERE map_uuid = ?
		`, id, id).Scan(&lastVersion).Error; err != nil {
			return fmt.Errorf("get last map version: %w", err)
		}

		nextVersion := strconv.Itoa(lastVersion + 1)

		res := tx.Model(&MapRecord{}).Where("uuid = ?", id).Updates(map[string]any{
			"current_version": nextVersion,
			"last_version":    lastVersion + 1,
			colUpdatedBy:      updatedBy,
			colUpdatedAt:      gorm.Expr("now()"),
		})
		if res.Error != nil {
			return fmt.Errorf("update map version: %w", res.Error)
		}

		if err := tx.Create(&mapVersionModel{MapUUID: id, Version: nextVersion, CreatedBy: updatedBy, Bounds: bounds}).Error; err != nil {
			return fmt.Errorf("record map version: %w", err)
		}

		m, err = loadMapWithOwner(ctx, tx, id)

		return err
	})
	if err != nil {
		return MapRecord{}, err
	}

	s.mapCache.invalidate(id)
	s.currentVersionCache.invalidate(id)

	return m, nil
}

type mapVersionModel struct {
	MapUUID   uuid.UUID         `gorm:"column:map_uuid;type:uuid;primaryKey"`
	Version   string            `gorm:"column:version;primaryKey"`
	CreatedAt time.Time         `gorm:"column:created_at;not null;default:now()"`
	CreatedBy string            `gorm:"column:created_by;not null"`
	Bounds    *MapVersionBounds `gorm:"column:bounds;type:jsonb"`
}

func (mapVersionModel) TableName() string { return "map_versions" }

// MapVersionRecord is one version in a map's history.
type MapVersionRecord struct {
	Version   string    `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`
	// Bounds is nil until computed.
	Bounds *MapVersionBounds `json:"bounds,omitempty"`
}

// ListMapVersions returns a map's versions, newest first, or ErrMapNotFound.
func (s *Store) ListMapVersions(ctx context.Context, id uuid.UUID) ([]MapVersionRecord, error) {
	if _, err := s.GetMap(ctx, id); err != nil {
		return nil, err
	}

	versions := []MapVersionRecord{}

	err := s.db.WithContext(ctx).Table("map_versions").
		Where("map_uuid = ?", id).
		Order("created_at DESC").
		Find(&versions).Error
	if err != nil {
		return nil, fmt.Errorf("list map versions: %w", err)
	}

	return versions, nil
}

// DeleteMapVersion removes a version with its geo objects and aliases, without
// touching files. It returns ErrMapNotFound, ErrMapVersionNotFound,
// ErrMapVersionCurrent (repoint currentVersion first) or ErrMapVersionSynced
// (the next sync would pull it back). The map row lock keeps the
// current-version check from going stale against concurrent uploads and edits.
func (s *Store) DeleteMapVersion(ctx context.Context, id uuid.UUID, version string) error {
	number, err := strconv.Atoi(version)
	if err != nil {
		// Versions are always stringified integers.
		return ErrMapVersionNotFound
	}

	var aliases []string

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var (
			current      string
			syncRemoteID uuid.NullUUID
		)

		err := tx.Raw(`SELECT current_version, sync_remote_id FROM maps WHERE uuid = ? FOR UPDATE`, id).Row().Scan(&current, &syncRemoteID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrMapNotFound
		}

		if err != nil {
			return fmt.Errorf("lock map: %w", err)
		}

		if syncRemoteID.Valid {
			return ErrMapVersionSynced
		}

		if current == version {
			return ErrMapVersionCurrent
		}

		// The cascade removes the aliases; remember them to drop their cache
		// entries.
		if err := tx.Raw(`SELECT alias FROM map_version_aliases WHERE map_uuid = ? AND version = ?`, id, version).Scan(&aliases).Error; err != nil {
			return fmt.Errorf("list version aliases: %w", err)
		}

		res := tx.Exec(`DELETE FROM map_versions WHERE map_uuid = ? AND version = ?`, id, version)
		if res.Error != nil {
			return fmt.Errorf("delete map version: %w", res.Error)
		}

		if res.RowsAffected == 0 {
			return ErrMapVersionNotFound
		}

		// Keep the number retired even if it was the highest one.
		if err := tx.Exec(`UPDATE maps SET last_version = GREATEST(last_version, ?) WHERE uuid = ?`, number, id).Error; err != nil {
			return fmt.Errorf("retire map version number: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	for _, alias := range aliases {
		s.mapAliasCache.invalidate(mapAliasKey{mapID: id, alias: alias})
	}

	return nil
}

// DeleteMap deletes a map with its versions and grants, or returns
// ErrMapNotFound.
func (s *Store) DeleteMap(ctx context.Context, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Where("uuid = ?", id).Delete(&MapRecord{})
	if res.Error != nil {
		return fmt.Errorf("delete map: %w", res.Error)
	}

	if res.RowsAffected == 0 {
		return ErrMapNotFound
	}

	s.mapCache.invalidate(id)
	s.currentVersionCache.invalidate(id)

	return nil
}
