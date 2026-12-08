package handler

import (
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

const maxGeoObjectGroupColorBodySize = 1 << 10 // 1 KiB

type geoObjectGroupPath struct {
	mapID   uuid.UUID
	version string
	name    string
}

// resolveGeoObjectGroupPath checks no permission.
func resolveGeoObjectGroupPath(w http.ResponseWriter, r *http.Request, st *postgres.Store) (p geoObjectGroupPath, ok bool) {
	mapID, ok := httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return geoObjectGroupPath{}, false
	}

	name := r.PathValue("name")
	if !domain.ValidGeoObjectGroupName(name) {
		http.Error(w, "invalid group name", http.StatusBadRequest)
		return geoObjectGroupPath{}, false
	}

	version, ok := resolveVersionSegment(w, r, st, mapID, r.PathValue("version"))
	if !ok {
		return geoObjectGroupPath{}, false
	}

	return geoObjectGroupPath{mapID: mapID, version: version, name: name}, true
}

// requireGeoObjectGroupWrite requires can_edit_geo_objects, like the geo
// objects the groups organize, and a map that isn't synced, since the next sync
// would overwrite its groups.
func requireGeoObjectGroupWrite(w http.ResponseWriter, r *http.Request, st *postgres.Store) (p geoObjectGroupPath, ok bool) {
	mapID, ok := httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return geoObjectGroupPath{}, false
	}

	if !requireMapPermission(w, r, st, mapID, access.ActionEditGeoObjects) {
		return geoObjectGroupPath{}, false
	}

	if !requireNotSynced(w, r, st, mapID) {
		return geoObjectGroupPath{}, false
	}

	return resolveGeoObjectGroupPath(w, r, st)
}

// GeoObjectGroupsListHandler serves GET
// /maps/{id}/version/{version}/geo-object-groups.
//
//nolint:dupl // structurally the same as resolveLayerPath/requireLayerWrite/MapLayersListHandler; each per-version sub-resource follows this same idiom, and a shared generic helper isn't worth the indirection here
func GeoObjectGroupsListHandler(st *postgres.Store) http.HandlerFunc {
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
// /maps/{id}/version/{version}/geo-object-groups/{name}, creating the group or
// setting its color from the optional "color" query parameter. Groups have no
// rename: the name is their identity.
func GeoObjectGroupPutHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requireGeoObjectGroupWrite(w, r, st)
		if !ok {
			return
		}

		var color *string

		if raw := r.URL.Query().Get("color"); raw != "" {
			c, err := domain.NormalizeGeoObjectGroupColor(raw)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			color = &c
		}

		info, err := st.SetGeoObjectGroup(r.Context(), p.mapID, p.version, p.name, color, auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, domain.ErrGeoObjectGroupInvalid, http.StatusNotFound, "version not found", "failed to save geo object group")
			return
		}

		auditlog.Record(r, st, auditlog.GeoObjectGroup("update", p.mapID, p.version, p.name, ""))

		httputil.WriteJSON(w, http.StatusOK, info)
	}
}

// GeoObjectGroupColorPutHandler serves PUT
// /maps/{id}/version/{version}/geo-object-groups/{name}/color with {"color":
// "#rrggbb"} or {"color": null}.
//
//nolint:dupl // structurally the same as MapLayerColorPutHandler; each per-version sub-resource's color endpoint follows this same idiom, and a shared generic helper isn't worth the indirection here
func GeoObjectGroupColorPutHandler(st *postgres.Store) http.HandlerFunc {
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
			writeStoreError(w, err, domain.ErrGeoObjectGroupNotFound, http.StatusNotFound, "geo object group not found", "failed to save geo object group color")
			return
		}

		auditlog.Record(r, st, auditlog.GeoObjectGroup("update", p.mapID, p.version, p.name, "color"))

		httputil.WriteJSON(w, http.StatusOK, info)
	}
}

func readGeoObjectGroupColorBody(w http.ResponseWriter, r *http.Request) (color *string, ok bool) {
	return readColorBody(w, r, maxGeoObjectGroupColorBodySize, domain.NormalizeGeoObjectGroupColor)
}

// GeoObjectGroupDeleteHandler serves DELETE
// /maps/{id}/version/{version}/geo-object-groups/{name}, ungrouping its geo
// objects. Like geo objects, it requires can_delete_geo_objects rather than
// can_edit_geo_objects.
func GeoObjectGroupDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapPermission(w, r, st, mapID, access.ActionDeleteGeoObjects) {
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
			writeStoreError(w, err, domain.ErrGeoObjectGroupNotFound, http.StatusNotFound, "geo object group not found", "failed to delete geo object group")
			return
		}

		auditlog.Record(r, st, auditlog.GeoObjectGroup("delete", p.mapID, p.version, p.name, ""))

		w.WriteHeader(http.StatusNoContent)
	}
}
