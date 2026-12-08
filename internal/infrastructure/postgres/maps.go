package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	UUID           uuid.UUID `json:"uuid" db:"uuid"`
	Name           string    `json:"name" db:"name"`
	Description    string    `json:"description" db:"description"`
	CurrentVersion string    `json:"currentVersion" db:"current_version"`
	// LastVersion includes deleted versions, so a number is never reused: tiles
	// are cached immutably for a year, so a reused number would keep showing
	// the deleted version's tiles.
	LastVersion      int  `json:"-" db:"last_version"`
	VisibleToAll     bool `json:"visibleToAll" db:"visible_to_all"`
	AnonymousAllowed bool `json:"anonymousAllowed" db:"anonymous_allowed"`
	// AddressSyncEnabled pushes the current version's geo objects to the
	// configured address server (see package addresssync).
	AddressSyncEnabled bool      `json:"addressSyncEnabled" db:"address_sync_enabled"`
	CreatedAt          time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt          time.Time `json:"updatedAt" db:"updated_at"`
	CreatedBy          string    `json:"createdBy" db:"created_by"`
	UpdatedBy          string    `json:"updatedBy" db:"updated_by"`
	OwnerID            int64     `json:"-" db:"owner_id"`
	// SyncRemoteID is nil for a local map. A synced map is read-only apart from
	// its permissions and owner, since every sync would overwrite other
	// changes.
	SyncRemoteID *uuid.UUID `json:"syncRemoteId,omitempty" db:"sync_remote_id"`
	// SyncRemoteName is the sync remote's name, read through mapSelect.
	SyncRemoteName string `json:"syncRemoteName,omitempty" db:"sync_remote_name"`
	// Owner can do everything with the map regardless of grants. It starts out
	// as CreatedBy but can be transferred. It is stored as owner_id and read
	// through mapSelect.
	Owner string `json:"owner" db:"owner"`
}

// mapSelect reads MapRecords with the owner's username and the sync remote's
// name. The latter is a subquery so sync_remotes columns can't make a
// condition's column ambiguous.
const mapSelect = `SELECT maps.uuid, maps.name, maps.description, maps.current_version, maps.last_version,
	maps.visible_to_all, maps.anonymous_allowed, maps.address_sync_enabled, maps.created_at, maps.updated_at,
	maps.created_by, maps.updated_by, maps.owner_id, maps.sync_remote_id, owner_user.username AS owner,
	COALESCE((SELECT sr.name FROM sync_remotes sr WHERE sr.id = maps.sync_remote_id), '') AS sync_remote_name
	FROM maps JOIN users owner_user ON owner_user.id = maps.owner_id`

// loadMapWithOwner takes q so callers inside a transaction can pass it.
func loadMapWithOwner(ctx context.Context, q querier, id uuid.UUID) (MapRecord, error) {
	m, err := queryOne[MapRecord](ctx, q, mapSelect+` WHERE maps.uuid = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return MapRecord{}, ErrMapNotFound
	}

	if err != nil {
		return MapRecord{}, fmt.Errorf("load map: %w", err)
	}

	return m, nil
}

func lookupUserID(ctx context.Context, q querier, username string) (int64, error) {
	var id int64

	err := q.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, username).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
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

	err = s.db.QueryRow(ctx, `
		INSERT INTO maps (uuid, name, description, current_version, visible_to_all, anonymous_allowed, created_by, updated_by, owner_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING created_at, updated_at
	`, m.UUID, m.Name, m.Description, m.CurrentVersion, m.VisibleToAll, m.AnonymousAllowed, m.CreatedBy, m.UpdatedBy, m.OwnerID).
		Scan(&m.CreatedAt, &m.UpdatedAt)
	if err != nil {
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

// apply adds f's set filters to c.
func (f MapFilter) apply(c *conds) {
	if f.Name != "" {
		c.add("maps.name ILIKE " + c.arg("%"+f.Name+"%"))
	}

	if f.CreatedBy != "" {
		c.add("maps.created_by = " + c.arg(f.CreatedBy))
	}

	if f.VisibleToAll != nil {
		c.add("maps.visible_to_all = " + c.arg(*f.VisibleToAll))
	}

	if f.AnonymousAllowed != nil {
		c.add("maps.anonymous_allowed = " + c.arg(*f.AnonymousAllowed))
	}
}

// ListMaps returns the maps username may see: visible to all, owned, or granted
// directly or through a group. bypassVisibility (is_admin, can_edit or
// can_delete) returns every map.
func (s *Store) ListMaps(ctx context.Context, username string, bypassVisibility bool, filter MapFilter) ([]MapRecord, error) {
	var c conds

	user := c.arg(username)
	c.add(`(` + c.arg(bypassVisibility) + `::boolean OR maps.visible_to_all OR owner_user.username = ` + user + ` OR EXISTS (
			SELECT 1 FROM map_permissions mp
			WHERE mp.map_uuid = maps.uuid AND mp.username = ` + user + `
			  AND (mp.can_view OR mp.can_edit OR mp.can_delete OR mp.can_edit_geo_objects OR mp.can_delete_geo_objects OR mp.can_view_all_versions)
		) OR EXISTS (
			SELECT 1 FROM group_map_permissions gmp
			JOIN group_members gm ON gm.group_id = gmp.group_id
			WHERE gmp.map_uuid = maps.uuid AND gm.username = ` + user + `
			  AND (gmp.can_view OR gmp.can_edit OR gmp.can_delete OR gmp.can_edit_geo_objects OR gmp.can_delete_geo_objects OR gmp.can_view_all_versions)
		))`)
	filter.apply(&c)

	maps, err := queryAll[MapRecord](ctx, s.db, mapSelect+c.where()+` ORDER BY maps.created_at DESC`, c.args...)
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

	err := s.db.QueryRow(ctx, `SELECT current_version FROM maps WHERE uuid = $1`, id).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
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
	tag, err := s.db.Exec(ctx, `
		UPDATE maps SET name = $2, description = $3, current_version = $4, visible_to_all = $5, anonymous_allowed = $6,
			address_sync_enabled = COALESCE($7, address_sync_enabled), updated_by = $8, updated_at = now()
		WHERE uuid = $1
	`, id, u.Name, u.Description, u.CurrentVersion, u.VisibleToAll, u.AnonymousAllowed, u.AddressSyncEnabled, u.UpdatedBy)
	if err != nil {
		return MapRecord{}, fmt.Errorf("update map: %w", err)
	}

	if tag.RowsAffected() == 0 {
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

	tag, err := s.db.Exec(ctx, `UPDATE maps SET owner_id = $2 WHERE uuid = $1`, id, ownerID)
	if err != nil {
		return MapRecord{}, fmt.Errorf("update map owner: %w", err)
	}

	if tag.RowsAffected() == 0 {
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

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var lastVersion int

		err := tx.QueryRow(ctx, `SELECT last_version FROM maps WHERE uuid = $1 FOR UPDATE`, id).Scan(&lastVersion)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMapNotFound
		}

		if err != nil {
			return fmt.Errorf("lock map: %w", err)
		}

		if err := tx.QueryRow(ctx, `
			SELECT GREATEST(COALESCE(MAX(version::int), 0), $2::bigint) FROM map_versions WHERE map_uuid = $1
		`, id, lastVersion).Scan(&lastVersion); err != nil {
			return fmt.Errorf("get last map version: %w", err)
		}

		nextVersion := strconv.Itoa(lastVersion + 1)

		if _, err := tx.Exec(ctx, `
			UPDATE maps SET current_version = $2, last_version = $3, updated_by = $4, updated_at = now() WHERE uuid = $1
		`, id, nextVersion, lastVersion+1, updatedBy); err != nil {
			return fmt.Errorf("update map version: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO map_versions (map_uuid, version, created_by, bounds) VALUES ($1, $2, $3, $4)
		`, id, nextVersion, updatedBy, bounds); err != nil {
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

// MapVersionRecord is one version in a map's history.
type MapVersionRecord struct {
	Version   string    `json:"version" db:"version"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	CreatedBy string    `json:"createdBy" db:"created_by"`
	// Bounds is nil until computed.
	Bounds *MapVersionBounds `json:"bounds,omitempty" db:"bounds"`
}

// ListMapVersions returns a map's versions, newest first, or ErrMapNotFound.
func (s *Store) ListMapVersions(ctx context.Context, id uuid.UUID) ([]MapVersionRecord, error) {
	if _, err := s.GetMap(ctx, id); err != nil {
		return nil, err
	}

	versions, err := queryAll[MapVersionRecord](ctx, s.db, `
		SELECT version, created_at, created_by, bounds FROM map_versions WHERE map_uuid = $1 ORDER BY created_at DESC
	`, id)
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

	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var (
			current      string
			syncRemoteID *uuid.UUID
		)

		err := tx.QueryRow(ctx, `SELECT current_version, sync_remote_id FROM maps WHERE uuid = $1 FOR UPDATE`, id).Scan(&current, &syncRemoteID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMapNotFound
		}

		if err != nil {
			return fmt.Errorf("lock map: %w", err)
		}

		if syncRemoteID != nil {
			return ErrMapVersionSynced
		}

		if current == version {
			return ErrMapVersionCurrent
		}

		// The cascade removes the aliases; remember them to drop their cache
		// entries.
		aliases, err = queryColumn[string](ctx, tx, `SELECT alias FROM map_version_aliases WHERE map_uuid = $1 AND version = $2`, id, version)
		if err != nil {
			return fmt.Errorf("list version aliases: %w", err)
		}

		tag, err := tx.Exec(ctx, `DELETE FROM map_versions WHERE map_uuid = $1 AND version = $2`, id, version)
		if err != nil {
			return fmt.Errorf("delete map version: %w", err)
		}

		if tag.RowsAffected() == 0 {
			return ErrMapVersionNotFound
		}

		// Keep the number retired even if it was the highest one.
		if _, err := tx.Exec(ctx, `UPDATE maps SET last_version = GREATEST(last_version, $2) WHERE uuid = $1`, id, number); err != nil {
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
	tag, err := s.db.Exec(ctx, `DELETE FROM maps WHERE uuid = $1`, id)
	if err != nil {
		return fmt.Errorf("delete map: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrMapNotFound
	}

	s.mapCache.invalidate(id)
	s.currentVersionCache.invalidate(id)

	return nil
}
