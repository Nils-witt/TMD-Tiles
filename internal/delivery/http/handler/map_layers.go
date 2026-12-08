package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

const maxLayerSize = 32 << 20 // 32 MiB

const maxLayerColorBodySize = 1 << 10 // 1 KiB

var geoJSONTypes = map[string]bool{
	"FeatureCollection":  true,
	"Feature":            true,
	"Point":              true,
	"MultiPoint":         true,
	"LineString":         true,
	"MultiLineString":    true,
	"Polygon":            true,
	"MultiPolygon":       true,
	"GeometryCollection": true,
}

// validateGeoJSON is deliberately shallow: only the top-level "type" is
// checked, since the renderer tolerates the rest.
func validateGeoJSON(data []byte) error {
	var probe struct {
		Type string `json:"type"`
	}

	if err := json.Unmarshal(data, &probe); err != nil {
		return errors.New("body is not a JSON object")
	}

	if !geoJSONTypes[probe.Type] {
		return errors.New("body is not GeoJSON: missing or unsupported top-level type")
	}

	return nil
}

type layerPath struct {
	mapID   uuid.UUID
	version string
	name    string
}

// resolveLayerPath checks no permission.
func resolveLayerPath(w http.ResponseWriter, r *http.Request, st *postgres.Store) (p layerPath, ok bool) {
	mapID, ok := httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return layerPath{}, false
	}

	name := r.PathValue("name")
	if !domain.ValidLayerName(name) {
		http.Error(w, "invalid layer name", http.StatusBadRequest)
		return layerPath{}, false
	}

	version, ok := resolveVersionSegment(w, r, st, mapID, r.PathValue("version"))
	if !ok {
		return layerPath{}, false
	}

	return layerPath{mapID: mapID, version: version, name: name}, true
}

// requireLayerWrite requires the permission to upload a version, and a map that
// isn't synced, since the next sync would overwrite its layers.
func requireLayerWrite(w http.ResponseWriter, r *http.Request, st *postgres.Store) (p layerPath, ok bool) {
	mapID, ok := httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return layerPath{}, false
	}

	if !requireMapPermission(w, r, st, mapID, access.ActionUploadVersion) {
		return layerPath{}, false
	}

	if !requireNotSynced(w, r, st, mapID) {
		return layerPath{}, false
	}

	return resolveLayerPath(w, r, st)
}

// MapLayersListHandler serves GET /maps/{id}/version/{version}/layers, without
// the layers' data.
//
//nolint:dupl // structurally the same as resolveGeoObjectGroupPath/requireGeoObjectGroupWrite/GeoObjectGroupsListHandler; each per-version sub-resource follows this same idiom, and a shared generic helper isn't worth the indirection here
func MapLayersListHandler(st *postgres.Store) http.HandlerFunc {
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

		layers, err := st.ListMapLayers(r.Context(), mapID, version)
		if err != nil {
			http.Error(w, "failed to list layers", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, layers)
	}
}

// MapLayerGetHandler serves GET /maps/{id}/version/{version}/layers/{name}.
func MapLayerGetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if _, ok := getViewableMap(w, r, st, mapID); !ok {
			return
		}

		p, ok := resolveLayerPath(w, r, st)
		if !ok {
			return
		}

		rec, err := st.GetMapLayer(r.Context(), p.mapID, p.version, p.name)
		if err != nil {
			writeStoreError(w, err, domain.ErrMapLayerNotFound, http.StatusNotFound, "layer not found", "failed to get layer")
			return
		}

		// Unlike tiles, a layer can be replaced, so it isn't cached as
		// immutable.
		w.Header().Set("Content-Type", "application/geo+json")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.WriteHeader(http.StatusOK)

		_, _ = w.Write(rec.Data)
	}
}

// MapLayerPutHandler serves PUT /maps/{id}/version/{version}/layers/{name} with
// the GeoJSON document as body, creating or replacing the layer. The optional
// "color" query parameter sets its color; without it a replaced layer keeps its
// color.
func MapLayerPutHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requireLayerWrite(w, r, st)
		if !ok {
			return
		}

		var color *string

		if raw := r.URL.Query().Get("color"); raw != "" {
			c, err := domain.NormalizeLayerColor(raw)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}

			color = &c
		}

		data, ok := readLayerBody(w, r)
		if !ok {
			return
		}

		info, err := st.SetMapLayer(r.Context(), p.mapID, p.version, p.name, data, color, auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, domain.ErrMapLayerInvalid, http.StatusNotFound, "version not found", "failed to save layer")
			return
		}

		auditlog.Record(r, st, auditlog.MapLayer("update", p.mapID, p.version, p.name, ""))

		httputil.WriteJSON(w, http.StatusOK, info)
	}
}

// MapLayerColorPutHandler serves PUT
// /maps/{id}/version/{version}/layers/{name}/color with {"color": "#rrggbb"} or
// {"color": null}, leaving the document alone.
//
//nolint:dupl // structurally the same as GeoObjectGroupColorPutHandler; each per-version sub-resource's color endpoint follows this same idiom, and a shared generic helper isn't worth the indirection here
func MapLayerColorPutHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requireLayerWrite(w, r, st)
		if !ok {
			return
		}

		color, ok := readLayerColorBody(w, r)
		if !ok {
			return
		}

		info, err := st.SetMapLayerColor(r.Context(), p.mapID, p.version, p.name, color, auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, domain.ErrMapLayerNotFound, http.StatusNotFound, "layer not found", "failed to save layer color")
			return
		}

		auditlog.Record(r, st, auditlog.MapLayer("update", p.mapID, p.version, p.name, "color"))

		httputil.WriteJSON(w, http.StatusOK, info)
	}
}

func readLayerColorBody(w http.ResponseWriter, r *http.Request) (color *string, ok bool) {
	return readColorBody(w, r, maxLayerColorBodySize, domain.NormalizeLayerColor)
}

// readLayerBody answers 413 for a too large body and 400 for one that isn't
// GeoJSON.
func readLayerBody(w http.ResponseWriter, r *http.Request) (data []byte, ok bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxLayerSize))
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			http.Error(w, "layer too large", http.StatusRequestEntityTooLarge)
			return nil, false
		}

		http.Error(w, "failed to read layer", http.StatusBadRequest)

		return nil, false
	}

	if err := validateGeoJSON(data); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}

	return data, true
}

// MapLayerDeleteHandler serves DELETE
// /maps/{id}/version/{version}/layers/{name}.
func MapLayerDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requireLayerWrite(w, r, st)
		if !ok {
			return
		}

		if err := st.DeleteMapLayer(r.Context(), p.mapID, p.version, p.name); err != nil {
			writeStoreError(w, err, domain.ErrMapLayerNotFound, http.StatusNotFound, "layer not found", "failed to delete layer")
			return
		}

		auditlog.Record(r, st, auditlog.MapLayer("delete", p.mapID, p.version, p.name, ""))

		w.WriteHeader(http.StatusNoContent)
	}
}
