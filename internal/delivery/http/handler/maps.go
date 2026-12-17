package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"unicode/utf8"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/usecase/mapdata"
)

const currentVersionKeyword = "current"

const maxMapDescriptionLen = 4000

type mapRequest struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	CurrentVersion   string `json:"currentVersion"`
	VisibleToAll     bool   `json:"visibleToAll"`
	AnonymousAllowed bool   `json:"anonymousAllowed"`
	// AddressSyncEnabled is optional on update, so clients that don't know it
	// leave it unchanged.
	AddressSyncEnabled *bool `json:"addressSyncEnabled,omitempty"`
}

func validMapDescription(description string) bool {
	return utf8.RuneCountInString(description) <= maxMapDescriptionLen
}

func writeStoreError(w http.ResponseWriter, err, sentinel error, sentinelStatus int, sentinelMsg, failMsg string) {
	if errors.Is(err, sentinel) {
		http.Error(w, sentinelMsg, sentinelStatus)
		return
	}

	http.Error(w, failMsg, http.StatusInternalServerError)
}

// readColorBody reads {"color": "#rrggbb" | null}, returning nil to remove the
// color. normalize validates a non-null color. It answers 400 for a body
// without "color" or with an invalid one.
func readColorBody(w http.ResponseWriter, r *http.Request, maxSize int64, normalize func(string) (string, error)) (color *string, ok bool) {
	var body struct {
		Color json.RawMessage `json:"color"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSize)).Decode(&body); err != nil {
		http.Error(w, "body must be a JSON object with a color", http.StatusBadRequest)
		return nil, false
	}

	if len(body.Color) == 0 {
		http.Error(w, "missing color; use null to remove it", http.StatusBadRequest)
		return nil, false
	}

	if bytes.Equal(body.Color, []byte("null")) {
		return nil, true
	}

	var raw string
	if err := json.Unmarshal(body.Color, &raw); err != nil {
		http.Error(w, "color must be a string or null", http.StatusBadRequest)
		return nil, false
	}

	c, err := normalize(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}

	return &c, true
}

// requireMapPermission answers 403, or 500 if the check fails (see
// access.Policy.CanActOnMap).
func requireMapPermission(w http.ResponseWriter, r *http.Request, st access.Store, mapID uuid.UUID, act access.Action) bool {
	allowed, err := access.New(st).CanActOnMap(r.Context(), auth.PrincipalFromContext(r.Context()), mapID, act)

	return requireAllowed(w, allowed, err)
}

// requireAllowed turns a refused access.Policy check into a 500 or 403,
// returning whether to continue.
func requireAllowed(w http.ResponseWriter, allowed bool, err error) bool {
	if err != nil {
		http.Error(w, "failed to check permissions", http.StatusInternalServerError)
		return false
	}

	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}

	return true
}

// requireNotSynced answers 409 for a synced map, since the next sync would
// overwrite the change; only permissions and owner stay changeable locally.
// Call it after the permission check, so a caller who couldn't change the map
// gets the same 403 either way.
func requireNotSynced(w http.ResponseWriter, r *http.Request, st *postgres.Store, mapID uuid.UUID) bool {
	m, err := st.GetMap(r.Context(), mapID)
	if err != nil {
		writeStoreError(w, err, domain.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to get map")
		return false
	}

	if m.SyncRemoteID != nil {
		http.Error(w, "map is synced from a remote and read-only; only its permissions and owner can be changed", http.StatusConflict)
		return false
	}

	return true
}

// requireMapAdmin answers 403 without revealing whether mapID exists, or 500 if
// the check fails (see access.Policy.CanAdminMap).
func requireMapAdmin(w http.ResponseWriter, r *http.Request, st access.Store, mapID uuid.UUID) bool {
	allowed, err := access.New(st).CanAdminMap(r.Context(), auth.PrincipalFromContext(r.Context()), mapID)

	return requireAllowed(w, allowed, err)
}

// requireMapView answers 403, or 500 if the check fails (see
// access.Policy.CanViewMap).
func requireMapView(w http.ResponseWriter, r *http.Request, st access.Store, m domain.MapRecord) bool {
	allowed, err := access.New(st).CanViewMap(r.Context(), auth.PrincipalFromContext(r.Context()), m)

	return requireAllowed(w, allowed, err)
}

// getViewableMap answers 404, 403 or 500, returning ok false when the caller
// should stop.
func getViewableMap(w http.ResponseWriter, r *http.Request, st access.Store, id uuid.UUID) (m domain.MapRecord, ok bool) {
	m, err := st.GetMap(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, domain.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to get map")
		return domain.MapRecord{}, false
	}

	if !requireMapView(w, r, st, m) {
		return domain.MapRecord{}, false
	}

	return m, true
}

// AnonymousTileAccess is the server-wide policy on top of each map's
// anonymousAllowed flag.
type AnonymousTileAccess struct {
	Disabled bool

	// AllowedSubnets empty means unrestricted.
	AllowedSubnets []*net.IPNet

	TrustedProxies []*net.IPNet
}

func (a AnonymousTileAccess) allows(r *http.Request, m domain.MapRecord) bool {
	return m.AnonymousAllowed && !a.Disabled &&
		httputil.IPInSubnets(httputil.ClientIP(r, a.TrustedProxies), a.AllowedSubnets)
}

// ServeMapVersionFileHandler serves an extracted tile file (or the version's
// index.json), the only route reachable without a token when the map and
// AnonymousTileAccess allow it. It answers only GET and HEAD, and never lists
// a directory. The router registers it for both the exact version pattern,
// which ends in a 404, and the wildcard file pattern.
func ServeMapVersionFileHandler(st *postgres.Store, dataRoot string, anonymous AnonymousTileAccess) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

			return
		}

		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		m, err := st.GetMap(r.Context(), id)
		if err != nil {
			writeStoreError(w, err, domain.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to get map")
			return
		}

		if !anonymous.allows(r, m) {
			if !RequireAuthenticated(w, r) || !requireMapView(w, r, st, m) {
				return
			}
		}

		rawVersion := r.PathValue("version")

		version, ok := resolveVersionSegment(w, r, st, id, rawVersion)
		if !ok {
			return
		}

		versionDir := tilearchive.MapVersionDir(dataRoot, id, version)
		prefix := "/maps/" + r.PathValue("id") + "/version/" + rawVersion + "/"

		w.Header().Set("Cache-Control", tileCacheControl(rawVersion, anonymous.sharedCacheable(r)))
		http.StripPrefix(prefix, http.FileServer(filesOnly{http.Dir(versionDir)})).ServeHTTP(w, r)
	}
}

// filesOnly hides directories as if they didn't exist, so a file server on it
// answers 404 instead of listing one.
type filesOnly struct {
	http.FileSystem
}

func (f filesOnly) Open(name string) (http.File, error) {
	file, err := f.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}

	if info.IsDir() {
		_ = file.Close()
		return nil, fs.ErrNotExist
	}

	return file, nil
}

const (
	// pinnedTileMaxAge applies to a numbered version privately. An hour is
	// about as long as access tokens usually live, so a browser cache keeps a
	// user's tiles not much longer than their token would have let them
	// fetch them.
	pinnedTileMaxAge = "3600"

	// movingTileMaxAge applies to "current" and aliases, which move to
	// another version when one is uploaded or the alias is set.
	movingTileMaxAge = "60"
)

// sharedCacheable reports whether a tile response to r may be stored by a
// shared cache and handed to anyone. That holds only for an anonymous request
// answered under the anonymous rules, without a subnet restriction a shared
// cache couldn't enforce. An authenticated response may include versions
// hidden from anonymous viewers.
func (a AnonymousTileAccess) sharedCacheable(r *http.Request) bool {
	return auth.UsernameFromContext(r.Context()) == "" && len(a.AllowedSubnets) == 0
}

// tileCacheControl picks the Cache-Control of a tile addressed by
// versionSegment. A numbered version's files never change, while "current"
// and aliases move.
func tileCacheControl(versionSegment string, sharedCacheable bool) string {
	pinned := classifyVersionSegment(versionSegment) == versionSegmentNumeric

	switch {
	case sharedCacheable && pinned:
		return "public, max-age=31536000, immutable"
	case sharedCacheable:
		return "public, max-age=" + movingTileMaxAge
	case pinned:
		return "private, max-age=" + pinnedTileMaxAge
	default:
		return "private, max-age=" + movingTileMaxAge
	}
}

// resolveCurrentVersion answers 404 for a map without a current version: an
// empty version would make tilearchive.MapVersionDir resolve to the map's root
// directory, exposing every version.
func resolveCurrentVersion(w http.ResponseWriter, r *http.Request, st *postgres.Store, id uuid.UUID) (version string, ok bool) {
	version, err := st.GetCurrentVersion(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, domain.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to get map")
		return "", false
	}

	if version == "" {
		http.Error(w, "map has no current version", http.StatusNotFound)
		return "", false
	}

	return version, true
}

type versionSegmentKind int

const (
	versionSegmentCurrent versionSegmentKind = iota
	versionSegmentNumeric
	versionSegmentAlias
)

// Versions are always stringified integers, so any other segment but "current"
// is an alias candidate.
func classifyVersionSegment(segment string) versionSegmentKind {
	switch {
	case segment == currentVersionKeyword:
		return versionSegmentCurrent
	case tilearchive.NumericSegmentRE.MatchString(segment):
		return versionSegmentNumeric
	default:
		return versionSegmentAlias
	}
}

// requireVersionView answers 404 for an unknown map, 403, or 500 if the check
// fails (see access.Policy.CanViewVersion).
func requireVersionView(w http.ResponseWriter, r *http.Request, st access.Store, mapID uuid.UUID, version string) bool {
	allowed, err := access.New(st).CanViewVersion(r.Context(), auth.PrincipalFromContext(r.Context()), mapID, version)
	if errors.Is(err, domain.ErrMapNotFound) {
		http.Error(w, "map not found", http.StatusNotFound)
		return false
	}

	return requireAllowed(w, allowed, err)
}

// resolveVersionSegment resolves "current", a version number or an alias to a
// version, answering 404 or 500 if that fails. It is the single chokepoint
// behind every version-scoped route, so it also enforces that a non-current
// version requires seeing all versions and that the version is within an API
// key's or MCP token's scope.
func resolveVersionSegment(w http.ResponseWriter, r *http.Request, st *postgres.Store, id uuid.UUID, segment string) (version string, ok bool) {
	switch classifyVersionSegment(segment) {
	case versionSegmentCurrent:
		version, ok = resolveCurrentVersion(w, r, st, id)

	case versionSegmentNumeric:
		version, ok = segment, true

	case versionSegmentAlias:
		resolved, err := st.GetMapVersionAlias(r.Context(), id, segment)
		if err != nil {
			writeStoreError(w, err, domain.ErrMapVersionAliasNotFound, http.StatusNotFound, "alias not found", "failed to resolve alias")
			return "", false
		}

		version, ok = resolved, true
	}

	if !ok {
		return "", false
	}

	// "current" resolved to the current version above, so it needs no check.
	if segment != currentVersionKeyword && !requireVersionView(w, r, st, id, version) {
		return "", false
	}

	allowed, err := access.New(st).ScopeAllowsVersion(r.Context(), auth.PrincipalFromContext(r.Context()), id, version)
	if !requireAllowed(w, allowed, err) {
		return "", false
	}

	return version, true
}

// MapsListHandler serves GET /maps: the maps the caller may see, within any API
// key or MCP token scope.
func MapsListHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := auth.UsernameFromContext(r.Context())

		perms, ok := GetPermissionsOrFail(w, r, st)
		if !ok {
			return
		}

		bypassVisibility := perms.GrantsMapVisibility()

		visibleToAll, ok := httputil.QueryBoolParam(w, r, "visibleToAll")
		if !ok {
			return
		}

		anonymousAllowed, ok := httputil.QueryBoolParam(w, r, "anonymousAllowed")
		if !ok {
			return
		}

		filter := domain.MapFilter{
			Name:             r.URL.Query().Get("name"),
			CreatedBy:        r.URL.Query().Get("createdBy"),
			VisibleToAll:     visibleToAll,
			AnonymousAllowed: anonymousAllowed,
		}

		maps, err := st.ListMaps(r.Context(), username, bypassVisibility, filter)
		if err != nil {
			http.Error(w, "failed to list maps", http.StatusInternalServerError)
			return
		}

		maps, err = access.New(st).FilterMapsByScope(r.Context(), auth.PrincipalFromContext(r.Context()), maps)
		if err != nil {
			http.Error(w, "failed to list maps", http.StatusInternalServerError)
			return
		}

		resp, err := withMapAccess(r, st, maps)
		if err != nil {
			http.Error(w, "failed to list maps", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, resp)
	}
}

// MapCreateHandler serves POST /maps. A map created through an MCP token joins
// the token's map list, through scopes (nil without MCP tokens).
func MapCreateHandler(st *postgres.Store, scopes MCPTokenScopes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !RequirePermission(w, r, st, func(p domain.Permissions) bool { return p.CanCreate }) {
			return
		}

		var req mapRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if req.Name == "" {
			http.Error(w, "name is required", http.StatusBadRequest)
			return
		}

		if !validMapDescription(req.Description) {
			http.Error(w, "description is too long", http.StatusBadRequest)
			return
		}

		m, err := st.CreateMap(r.Context(), domain.NewMap{
			Name:             req.Name,
			Description:      req.Description,
			CurrentVersion:   req.CurrentVersion,
			VisibleToAll:     req.VisibleToAll,
			AnonymousAllowed: req.AnonymousAllowed,
			CreatedBy:        auth.UsernameFromContext(r.Context()),
		})
		if err != nil {
			http.Error(w, "failed to create map", http.StatusInternalServerError)
			return
		}

		auditlog.Record(r, st, auditlog.Map("create", m.UUID, fmt.Sprintf("name=%q visibleToAll=%v anonymousAllowed=%v", m.Name, m.VisibleToAll, m.AnonymousAllowed)))
		addCreatedMapToMCPToken(r, st, scopes, m.UUID)

		httputil.WriteJSON(w, http.StatusCreated, m)
	}
}

// GetMapHandler serves GET /maps/{id}.
func GetMapHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		m, ok := getViewableMap(w, r, st, id)
		if !ok {
			return
		}

		mapAccess, err := access.New(st).MapAccess(r.Context(), auth.PrincipalFromContext(r.Context()), m)
		if err != nil {
			http.Error(w, "failed to check permissions", http.StatusInternalServerError)
			return
		}

		resp := mapDetailResponse{MapRecord: m, Access: mapAccess}

		state, err := st.GetAddressSyncState(r.Context(), id)

		switch {
		case err == nil:
			resp.AddressSync = &state
		case !errors.Is(err, domain.ErrAddressSyncStateNotFound):
			http.Error(w, "failed to get map", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, resp)
	}
}

// mapResponse is a map plus what the caller may do with it, which the web UI
// reads to disable the actions the server would refuse.
type mapResponse struct {
	domain.MapRecord

	Access domain.MapAccess `json:"access"`
}

// withMapAccess pairs each map with the caller's access to it.
func withMapAccess(r *http.Request, st access.Store, maps []domain.MapRecord) ([]mapResponse, error) {
	pol := access.New(st)
	p := auth.PrincipalFromContext(r.Context())
	resp := make([]mapResponse, 0, len(maps))

	for _, m := range maps {
		mapAccess, err := pol.MapAccess(r.Context(), p, m)
		if err != nil {
			return nil, err
		}

		resp = append(resp, mapResponse{MapRecord: m, Access: mapAccess})
	}

	return resp, nil
}

// mapDetailResponse is a map, the caller's access to it, and the outcome of
// its last address sync, if any.
type mapDetailResponse struct {
	mapResponse

	AddressSync *domain.AddressSyncState `json:"addressSync,omitempty"`
}

// UpdateMapHandler serves PUT /maps/{id}. addressSyncAvailable reports
// whether an address server is configured, without which address sync can't
// be switched on.
func UpdateMapHandler(st *postgres.Store, addressSyncAvailable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		updateMapItem(w, r, st, id, addressSyncAvailable)
	}
}

// DeleteMapHandler serves DELETE /maps/{id}.
func DeleteMapHandler(st *postgres.Store, dataRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		deleteMapItem(w, r, st, dataRoot, id)
	}
}

func updateMapItem(w http.ResponseWriter, r *http.Request, st *postgres.Store, id uuid.UUID, addressSyncAvailable bool) {
	if !requireMapPermission(w, r, st, id, access.ActionEditMap) {
		return
	}

	if !requireNotSynced(w, r, st, id) {
		return
	}

	var req mapRequest
	if !httputil.DecodeJSON(w, r, &req) {
		return
	}

	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	if !validMapDescription(req.Description) {
		http.Error(w, "description is too long", http.StatusBadRequest)
		return
	}

	if req.AddressSyncEnabled != nil && *req.AddressSyncEnabled && !addressSyncAvailable {
		http.Error(w, "no address server is configured", http.StatusBadRequest)
		return
	}

	m, err := st.UpdateMap(r.Context(), id, domain.MapUpdate{
		Name:               req.Name,
		Description:        req.Description,
		CurrentVersion:     req.CurrentVersion,
		VisibleToAll:       req.VisibleToAll,
		AnonymousAllowed:   req.AnonymousAllowed,
		AddressSyncEnabled: req.AddressSyncEnabled,
		UpdatedBy:          auth.UsernameFromContext(r.Context()),
	})
	if err != nil {
		writeStoreError(w, err, domain.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to update map")
		return
	}

	auditlog.Record(r, st, auditlog.Map("update", m.UUID, fmt.Sprintf(
		"name=%q visibleToAll=%v anonymousAllowed=%v addressSyncEnabled=%v",
		m.Name, m.VisibleToAll, m.AnonymousAllowed, m.AddressSyncEnabled,
	)))

	httputil.WriteJSON(w, http.StatusOK, m)
}

func deleteMapItem(w http.ResponseWriter, r *http.Request, st *postgres.Store, dataRoot string, id uuid.UUID) {
	if !requireMapPermission(w, r, st, id, access.ActionDeleteMap) {
		return
	}

	// The sync removes a synced map once its remote stops listing it.
	if !requireNotSynced(w, r, st, id) {
		return
	}

	err := mapdata.Delete(r.Context(), st, tilearchive.DataRoot(dataRoot), id)

	switch {
	case errors.Is(err, domain.ErrMapNotFound):
		http.Error(w, "map not found", http.StatusNotFound)
		return
	case errors.Is(err, mapdata.ErrFilesLeft):
		slog.Error("failed to remove map data files", "map_id", id, "error", err)
	case err != nil:
		http.Error(w, "failed to delete map", http.StatusInternalServerError)
		return
	}

	auditlog.Record(r, st, auditlog.Map("delete", id, ""))

	w.WriteHeader(http.StatusNoContent)
}

// MapVersionsHandler serves GET /maps/{id}/versions, narrowed to the versions
// the caller may see (see viewableMapVersions).
func MapVersionsHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		m, ok := getViewableMap(w, r, st, id)
		if !ok {
			return
		}

		versions, err := viewableMapVersions(r.Context(), st, m)
		if err != nil {
			writeStoreError(w, err, domain.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to list map versions")
			return
		}

		httputil.WriteJSON(w, http.StatusOK, versions)
	}
}

// viewableMapVersions lists m's versions newest first, narrowed by
// access.Policy.ViewableVersions. The caller must have checked that the user
// may view m.
func viewableMapVersions(ctx context.Context, st *postgres.Store, m domain.MapRecord) ([]domain.MapVersionRecord, error) {
	versions, err := st.ListMapVersions(ctx, m.UUID)
	if err != nil {
		return nil, err
	}

	return access.New(st).ViewableVersions(ctx, auth.PrincipalFromContext(ctx), m, versions)
}

// MapVersionDeleteHandler serves DELETE /maps/{id}/version/{version}
// (admin-only), removing the version's rows and files. Only a version number is
// accepted, never "current" or an alias, so the target is unambiguous.
func MapVersionDeleteHandler(st *postgres.Store, dataRoot string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		version := r.PathValue("version")
		if !tilearchive.NumericSegmentRE.MatchString(version) {
			http.Error(w, "invalid version", http.StatusBadRequest)
			return
		}

		allowed, err := access.New(st).ScopeAllowsVersion(r.Context(), auth.PrincipalFromContext(r.Context()), id, version)
		if !requireAllowed(w, allowed, err) {
			return
		}

		err = mapdata.DeleteVersion(r.Context(), st, tilearchive.DataRoot(dataRoot), id, version)

		switch {
		case errors.Is(err, mapdata.ErrFilesLeft):
			slog.Error("failed to remove map version files", "map_id", id, "version", version, "error", err)
		case errors.Is(err, domain.ErrMapNotFound):
			http.Error(w, "map not found", http.StatusNotFound)
			return
		case errors.Is(err, domain.ErrMapVersionNotFound):
			http.Error(w, "version not found", http.StatusNotFound)
			return
		case errors.Is(err, domain.ErrMapVersionCurrent):
			http.Error(w, "cannot delete the map's current version; change currentVersion first", http.StatusConflict)
			return
		case errors.Is(err, domain.ErrMapVersionSynced):
			http.Error(w, "cannot delete a version of a synced map; the next sync would restore it", http.StatusConflict)
			return
		case err != nil:
			http.Error(w, "failed to delete map version", http.StatusInternalServerError)
			return
		}

		auditlog.Record(r, st, auditlog.MapVersion("delete", id, version))

		w.WriteHeader(http.StatusNoContent)
	}
}

type mapPermissionRequest struct {
	CanView             bool `json:"canView"`
	CanEdit             bool `json:"canEdit"`
	CanDelete           bool `json:"canDelete"`
	CanEditGeoObjects   bool `json:"canEditGeoObjects"`
	CanDeleteGeoObjects bool `json:"canDeleteGeoObjects"`
	CanViewAllVersions  bool `json:"canViewAllVersions"`
}

func (req mapPermissionRequest) grant() domain.MapPermission {
	return domain.MapPermission(req)
}

func describeGrant(mp domain.MapPermission) string {
	return fmt.Sprintf("view=%v edit=%v delete=%v editGeo=%v deleteGeo=%v viewAllVersions=%v", mp.CanView, mp.CanEdit, mp.CanDelete, mp.CanEditGeoObjects, mp.CanDeleteGeoObjects, mp.CanViewAllVersions)
}

// MapPermissionsListHandler serves GET /maps/{id}/permissions. Managing a map's
// grants requires being an admin or its owner.
func MapPermissionsListHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapAdmin(w, r, st, id) {
			return
		}

		perms, err := st.ListMapPermissions(r.Context(), id)
		if err != nil {
			http.Error(w, "failed to list map permissions", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, perms)
	}
}

// MapPermissionSetHandler serves PUT /maps/{id}/permissions/{username}.
func MapPermissionSetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapAdmin(w, r, st, id) {
			return
		}

		username := r.PathValue("username")

		var req mapPermissionRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		p, err := st.SetMapPermission(r.Context(), id, username, req.grant(), auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, domain.ErrMapPermissionInvalid, http.StatusBadRequest, "map or username does not exist", "failed to set map permission")
			return
		}

		auditlog.Record(r, st, auditlog.MapPermission("grant", id, username, describeGrant(req.grant())))

		httputil.WriteJSON(w, http.StatusOK, p)
	}
}

// MapPermissionDeleteHandler serves DELETE /maps/{id}/permissions/{username}.
func MapPermissionDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapAdmin(w, r, st, id) {
			return
		}

		username := r.PathValue("username")

		if err := st.DeleteMapPermission(r.Context(), id, username); err != nil {
			http.Error(w, "failed to delete map permission", http.StatusInternalServerError)
			return
		}

		auditlog.Record(r, st, auditlog.MapPermission("revoke", id, username, ""))

		w.WriteHeader(http.StatusNoContent)
	}
}

// A group's grant is what each of its members gets.
type groupMapPermissionRequest = mapPermissionRequest

// GroupMapPermissionsListHandler serves GET /maps/{id}/group-permissions.
func GroupMapPermissionsListHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapAdmin(w, r, st, id) {
			return
		}

		perms, err := st.ListGroupMapPermissions(r.Context(), id)
		if err != nil {
			http.Error(w, "failed to list group map permissions", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, perms)
	}
}

// GroupMapPermissionSetHandler serves PUT
// /maps/{id}/group-permissions/{groupId}.
func GroupMapPermissionSetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapAdmin(w, r, st, id) {
			return
		}

		groupID, ok := httputil.PathUUID(w, r, "groupId", "group id")
		if !ok {
			return
		}

		var req groupMapPermissionRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		p, err := st.SetGroupMapPermission(r.Context(), id, groupID, req.grant(), auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, domain.ErrMapPermissionInvalid, http.StatusBadRequest, "map or group does not exist", "failed to set group map permission")
			return
		}

		auditlog.Record(r, st, auditlog.GroupMapPermission("grant", id, groupID, describeGrant(req.grant())))

		httputil.WriteJSON(w, http.StatusOK, p)
	}
}

// GroupMapPermissionDeleteHandler serves DELETE
// /maps/{id}/group-permissions/{groupId}.
func GroupMapPermissionDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapAdmin(w, r, st, id) {
			return
		}

		groupID, ok := httputil.PathUUID(w, r, "groupId", "group id")
		if !ok {
			return
		}

		if err := st.DeleteGroupMapPermission(r.Context(), id, groupID); err != nil {
			http.Error(w, "failed to delete group map permission", http.StatusInternalServerError)
			return
		}

		auditlog.Record(r, st, auditlog.GroupMapPermission("revoke", id, groupID, ""))

		w.WriteHeader(http.StatusNoContent)
	}
}

type mapOwnerRequest struct {
	Owner string `json:"owner"`
}

// MapOwnerGetHandler serves GET /maps/{id}/owner.
func MapOwnerGetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		m, ok := getViewableMap(w, r, st, id)
		if !ok {
			return
		}

		httputil.WriteJSON(w, http.StatusOK, mapOwnerRequest{Owner: m.Owner})
	}
}

// MapOwnerSetHandler serves PUT /maps/{id}/owner. Like managing grants, it
// requires being an admin or the current owner.
func MapOwnerSetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapAdmin(w, r, st, id) {
			return
		}

		var req mapOwnerRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if req.Owner == "" {
			http.Error(w, "owner is required", http.StatusBadRequest)
			return
		}

		m, err := st.UpdateMapOwner(r.Context(), id, req.Owner)
		if errors.Is(err, domain.ErrMapNotFound) {
			http.Error(w, "map not found", http.StatusNotFound)
			return
		}

		if err != nil {
			writeStoreError(w, err, domain.ErrUserNotFound, http.StatusBadRequest, "owner does not exist", "failed to update map owner")
			return
		}

		auditlog.Record(r, st, auditlog.MapOwner("update", id, req.Owner))

		httputil.WriteJSON(w, http.StatusOK, mapOwnerRequest{Owner: m.Owner})
	}
}
