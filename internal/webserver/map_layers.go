package webserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"

	"nilswitt.dev/tileserve-go/internal/store"
)

// maxLayerSize caps the body of a layer upload.
const maxLayerSize = 32 << 20 // 32 MiB

// maxLayerColorBodySize caps the body of a layer color change.
const maxLayerColorBodySize = 1 << 10 // 1 KiB

// geoJSONTypes are the values a GeoJSON document's top-level "type" may have.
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

// validateGeoJSON checks that data is a JSON object whose top-level "type" is
// a GeoJSON type. It is deliberately shallow: the map renderer tolerates
// whatever else a document contains.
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

// layerPath is the map, version and layer name a layer request addresses.
type layerPath struct {
	mapID   uuid.UUID
	version string
	name    string
}

// resolveLayerPath parses the {id}, {version} and {name} path values of a
// layer request, writing the error response and returning ok=false if any of
// them is invalid. It does not check any permission.
func resolveLayerPath(w http.ResponseWriter, r *http.Request, st *store.Store) (p layerPath, ok bool) {
	mapID, ok := httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return layerPath{}, false
	}

	name := r.PathValue("name")
	if !store.ValidLayerName(name) {
		http.Error(w, "invalid layer name", http.StatusBadRequest)
		return layerPath{}, false
	}

	version, ok := resolveVersionSegment(w, r, st, mapID, r.PathValue("version"))
	if !ok {
		return layerPath{}, false
	}

	return layerPath{mapID: mapID, version: version, name: name}, true
}

// requireLayerWrite checks that the acting user may change layers of the
// addressed map (the same permission as uploading a version) and that the
// map isn't mirrored from a sync remote, whose layers the next sync would
// overwrite. It writes the error response and returns ok=false otherwise.
func requireLayerWrite(w http.ResponseWriter, r *http.Request, st *store.Store) (p layerPath, ok bool) {
	mapID, ok := httputil.PathUUID(w, r, "id", "map id")
	if !ok {
		return layerPath{}, false
	}

	if !requireMapPermission(w, r, st, mapID,
		func(p store.Permissions) bool { return p.CanCreate },
		func(mp store.MapPermission) bool { return mp.CanEdit },
	) {
		return layerPath{}, false
	}

	m, err := st.GetMap(r.Context(), mapID)
	if err != nil {
		writeStoreError(w, err, store.ErrMapNotFound, http.StatusNotFound, "map not found", "failed to get map")
		return layerPath{}, false
	}

	if m.SyncRemoteID != nil {
		http.Error(w, "cannot change layers of a synced map; the next sync would overwrite them", http.StatusConflict)
		return layerPath{}, false
	}

	return resolveLayerPath(w, r, st)
}

// MapLayersListHandler serves GET /maps/{id}/version/{version}/layers: lists
// the GeoJSON layers of a map version, without their data (requires view
// access to the map).
func MapLayersListHandler(st *store.Store) http.HandlerFunc {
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

// MapLayerGetHandler serves GET /maps/{id}/version/{version}/layers/{name}:
// returns the layer's GeoJSON document (requires view access to the map).
func MapLayerGetHandler(st *store.Store) http.HandlerFunc {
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
			writeStoreError(w, err, store.ErrMapLayerNotFound, http.StatusNotFound, "layer not found", "failed to get layer")
			return
		}

		// Unlike tiles, a layer can be replaced, so it must not be cached as immutable.
		w.Header().Set("Content-Type", "application/geo+json")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.WriteHeader(http.StatusOK)

		_, _ = w.Write(rec.Data)
	}
}

// MapLayerPutHandler serves PUT /maps/{id}/version/{version}/layers/{name}:
// creates the layer, or replaces its GeoJSON document if it exists. The
// request body is the GeoJSON document itself. The optional "color" query
// parameter ("#rrggbb") sets the layer's color; without it a replaced layer
// keeps its color. Requires the same permission as uploading a version;
// layers of synced maps are refused with 409.
func MapLayerPutHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requireLayerWrite(w, r, st)
		if !ok {
			return
		}

		var color *string

		if raw := r.URL.Query().Get("color"); raw != "" {
			c, err := store.NormalizeLayerColor(raw)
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
			writeStoreError(w, err, store.ErrMapLayerInvalid, http.StatusNotFound, "version not found", "failed to save layer")
			return
		}

		auditlog.RecordAudit(r, st, "update", "map_version_layer", p.mapID.String()+":"+p.version+":"+p.name, "")

		httputil.WriteJSON(w, http.StatusOK, info)
	}
}

// MapLayerColorPutHandler serves PUT /maps/{id}/version/{version}/layers/{name}/color:
// sets the color an existing layer is drawn in, without touching its
// document. The request body is {"color": "#rrggbb"}, or {"color": null} to
// remove the color. Requires the same permission as uploading a version;
// layers of synced maps are refused with 409.
func MapLayerColorPutHandler(st *store.Store) http.HandlerFunc {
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
			writeStoreError(w, err, store.ErrMapLayerNotFound, http.StatusNotFound, "layer not found", "failed to save layer color")
			return
		}

		auditlog.RecordAudit(r, st, "update", "map_version_layer", p.mapID.String()+":"+p.version+":"+p.name, "color")

		httputil.WriteJSON(w, http.StatusOK, info)
	}
}

// readLayerColorBody reads the body of a layer color change: the color to
// store, or nil to remove it. It writes the error response (400 for a body
// without "color" or with something that isn't a "#rrggbb" color) and
// returns ok=false otherwise.
func readLayerColorBody(w http.ResponseWriter, r *http.Request) (color *string, ok bool) {
	var body struct {
		Color json.RawMessage `json:"color"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLayerColorBodySize)).Decode(&body); err != nil {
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

	c, err := store.NormalizeLayerColor(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}

	return &c, true
}

// readLayerBody reads and validates a layer upload's body, writing the error
// response (413 too large, 400 not GeoJSON) and returning ok=false otherwise.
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

// MapLayerDeleteHandler serves DELETE /maps/{id}/version/{version}/layers/{name}.
// Requires the same permission as uploading a version; layers of synced maps
// are refused with 409.
func MapLayerDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requireLayerWrite(w, r, st)
		if !ok {
			return
		}

		if err := st.DeleteMapLayer(r.Context(), p.mapID, p.version, p.name); err != nil {
			writeStoreError(w, err, store.ErrMapLayerNotFound, http.StatusNotFound, "layer not found", "failed to delete layer")
			return
		}

		auditlog.RecordAudit(r, st, "delete", "map_version_layer", p.mapID.String()+":"+p.version+":"+p.name, "")

		w.WriteHeader(http.StatusNoContent)
	}
}
