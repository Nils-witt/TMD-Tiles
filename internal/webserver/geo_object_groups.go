package webserver

import (
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"

	"nilswitt.dev/tileserve-go/internal/store"
)

// maxGeoObjectGroupColorBodySize caps the body of a group color change.
const maxGeoObjectGroupColorBodySize = 1 << 10 // 1 KiB

// geoObjectGroupPath is the map, version and group name a geo object group
// request addresses.
type geoObjectGroupPath struct {
	mapID   uuid.UUID
	version string
	name    string
}

// resolveGeoObjectGroupPath parses the {id}, {version} and {name} path
// values of a geo object group request, writing the error response and
// returning ok=false if any of them is invalid. It does not check any
// permission.
//
//nolint:dupl // structurally the same as resolveLayerPath/requireLayerWrite/MapLayersListHandler; each per-version sub-resource follows this same idiom, and a shared generic helper isn't worth the indirection here
func resolveGeoObjectGroupPath(w http.ResponseWriter, r *http.Request, st *store.Store) (p geoObjectGroupPath, ok bool) {
	mapID, ok := httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return geoObjectGroupPath{}, false
	}

	name := r.PathValue("name")
	if !store.ValidGeoObjectGroupName(name) {
		http.Error(w, "invalid group name", http.StatusBadRequest)
		return geoObjectGroupPath{}, false
	}

	version, ok := resolveVersionSegment(w, r, st, mapID, r.PathValue("version"))
	if !ok {
		return geoObjectGroupPath{}, false
	}

	return geoObjectGroupPath{mapID: mapID, version: version, name: name}, true
}

// requireGeoObjectGroupWrite checks that the acting user may create or
// rewrite geo object groups of the addressed map — the acting user's
// can_edit_geo_objects permission (global or per-map), the same one that
// gates the geo objects the groups organize, separate from the map's own
// can_edit — and that the map isn't mirrored from a sync remote, whose
// groups the next sync would overwrite. It writes the error response and
// returns ok=false otherwise.
func requireGeoObjectGroupWrite(w http.ResponseWriter, r *http.Request, st *store.Store) (p geoObjectGroupPath, ok bool) {
	mapID, ok := httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return geoObjectGroupPath{}, false
	}

	if !requireMapPermission(w, r, st, mapID,
		func(p store.Permissions) bool { return p.CanEditGeoObjects },
		func(mp store.MapPermission) bool { return mp.CanEditGeoObjects },
	) {
		return geoObjectGroupPath{}, false
	}

	if !requireNotSynced(w, r, st, mapID) {
		return geoObjectGroupPath{}, false
	}

	return resolveGeoObjectGroupPath(w, r, st)
}

// GeoObjectGroupsListHandler serves GET
// /maps/{id}/version/{version}/geo-object-groups: lists the geo object
// groups of a map version (requires view access to the map).
func GeoObjectGroupsListHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if _, ok := getViewableMap(w, r, st, mapID); !ok {
			return
		}

		version, ok := resolveVersionSegment(w, r, st, mapID, r.PathValue("version"))
		if !ok {
			return
		}

		groups, err := st.ListGeoObjectGroups(r.Context(), mapID, version)
		if err != nil {
			http.Error(w, "failed to list geo object groups", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, groups)
	}
}

// GeoObjectGroupPutHandler serves PUT
// /maps/{id}/version/{version}/geo-object-groups/{name}: creates the group,
// or updates its color if it already exists. There is no rename — a group's
// name is its identity, same as a layer's (see store.ValidGeoObjectGroupName).
// The optional "color" query parameter ("#rrggbb") sets the group's color;
// without it an existing group keeps its color and a new one has none.
// Requires can_edit_geo_objects (global or per-map); groups of a map
// mirrored from a sync remote are refused with 409.
func GeoObjectGroupPutHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requireGeoObjectGroupWrite(w, r, st)
		if !ok {
			return
		}

		var color *string

		if raw := r.URL.Query().Get("color"); raw != "" {
			c, err := store.NormalizeGeoObjectGroupColor(raw)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			color = &c
		}

		info, err := st.SetGeoObjectGroup(r.Context(), p.mapID, p.version, p.name, color, auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, store.ErrGeoObjectGroupInvalid, http.StatusNotFound, "version not found", "failed to save geo object group")
			return
		}

		auditlog.RecordAudit(r, st, "update", "geo_object_group", p.mapID.String()+":"+p.version+":"+p.name, "")

		httputil.WriteJSON(w, http.StatusOK, info)
	}
}

// GeoObjectGroupColorPutHandler serves PUT
// /maps/{id}/version/{version}/geo-object-groups/{name}/color: sets the
// color an existing group is drawn in. The request body is
// {"color": "#rrggbb"}, or {"color": null} to remove it. Counts as an update
// of the group, so a sync notices it. Same permission rule, and the same 409
// for synced maps, as GeoObjectGroupPutHandler.
//
//nolint:dupl // structurally the same as MapLayerColorPutHandler; each per-version sub-resource's color endpoint follows this same idiom, and a shared generic helper isn't worth the indirection here
func GeoObjectGroupColorPutHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requireGeoObjectGroupWrite(w, r, st)
		if !ok {
			return
		}

		color, ok := readGeoObjectGroupColorBody(w, r)
		if !ok {
			return
		}

		info, err := st.SetGeoObjectGroupColor(r.Context(), p.mapID, p.version, p.name, color, auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, store.ErrGeoObjectGroupNotFound, http.StatusNotFound, "geo object group not found", "failed to save geo object group color")
			return
		}

		auditlog.RecordAudit(r, st, "update", "geo_object_group", p.mapID.String()+":"+p.version+":"+p.name, "color")

		httputil.WriteJSON(w, http.StatusOK, info)
	}
}

// readGeoObjectGroupColorBody reads the body of a group color change: the
// color to store, or nil to remove it. It writes the error response (400
// for a body without "color" or with something that isn't a "#rrggbb"
// color) and returns ok=false otherwise.
func readGeoObjectGroupColorBody(w http.ResponseWriter, r *http.Request) (color *string, ok bool) {
	return readColorBody(w, r, maxGeoObjectGroupColorBodySize, store.NormalizeGeoObjectGroupColor)
}

// GeoObjectGroupDeleteHandler serves DELETE
// /maps/{id}/version/{version}/geo-object-groups/{name}: deletes the group.
// Its geo objects are not deleted, only ungrouped. Requires
// can_delete_geo_objects (global or per-map) rather than
// can_edit_geo_objects, matching GeoObjectDeleteHandler's own split between
// editing and deleting; groups of a map mirrored from a sync remote are
// refused with 409.
func GeoObjectGroupDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapPermission(w, r, st, mapID,
			func(p store.Permissions) bool { return p.CanDeleteGeoObjects },
			func(mp store.MapPermission) bool { return mp.CanDeleteGeoObjects },
		) {
			return
		}

		if !requireNotSynced(w, r, st, mapID) {
			return
		}

		p, ok := resolveGeoObjectGroupPath(w, r, st)
		if !ok {
			return
		}

		if err := st.DeleteGeoObjectGroup(r.Context(), p.mapID, p.version, p.name); err != nil {
			writeStoreError(w, err, store.ErrGeoObjectGroupNotFound, http.StatusNotFound, "geo object group not found", "failed to delete geo object group")
			return
		}

		auditlog.RecordAudit(r, st, "delete", "geo_object_group", p.mapID.String()+":"+p.version+":"+p.name, "")

		w.WriteHeader(http.StatusNoContent)
	}
}
