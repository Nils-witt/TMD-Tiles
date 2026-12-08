package handler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

type geoObjectRequest struct {
	Name         string   `json:"name"`
	ExternalID   string   `json:"externalId"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	Street       string   `json:"street"`
	HouseNumber  string   `json:"housenumber"`
	Postcode     string   `json:"postcode"`
	City         string   `json:"city"`
	CityDistrict string   `json:"cityDistrict"`
	// Unknown group names are rejected with 400.
	Groups []string `json:"groups"`
}

// input converts a decoded request into the store's input for actor. Latitude
// and longitude must be set, which decodeGeoObjectRequest guarantees.
func (req geoObjectRequest) input(actor string) domain.GeoObjectInput {
	return domain.GeoObjectInput{
		Name:         req.Name,
		ExternalID:   req.ExternalID,
		Latitude:     *req.Latitude,
		Longitude:    *req.Longitude,
		Street:       req.Street,
		HouseNumber:  req.HouseNumber,
		Postcode:     req.Postcode,
		City:         req.City,
		CityDistrict: req.CityDistrict,
		Groups:       req.Groups,
		Actor:        actor,
	}
}

// Latitude and longitude are pointers so a missing value is distinguishable
// from 0.
func decodeGeoObjectRequest(w http.ResponseWriter, r *http.Request) (req geoObjectRequest, ok bool) {
	if !httputil.DecodeJSON(w, r, &req) {
		return geoObjectRequest{}, false
	}

	if req.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return geoObjectRequest{}, false
	}

	if req.Latitude == nil || req.Longitude == nil {
		http.Error(w, "latitude and longitude are required", http.StatusBadRequest)
		return geoObjectRequest{}, false
	}

	return req, true
}

// geoObjectFilterFromQuery answers 400 unless minLat/maxLat/minLon/maxLon are
// all given or none.
func geoObjectFilterFromQuery(w http.ResponseWriter, r *http.Request) (filter domain.GeoObjectFilter, ok bool) {
	minLat, ok := httputil.QueryFloatParam(w, r, "minLat")
	if !ok {
		return domain.GeoObjectFilter{}, false
	}

	maxLat, ok := httputil.QueryFloatParam(w, r, "maxLat")
	if !ok {
		return domain.GeoObjectFilter{}, false
	}

	minLon, ok := httputil.QueryFloatParam(w, r, "minLon")
	if !ok {
		return domain.GeoObjectFilter{}, false
	}

	maxLon, ok := httputil.QueryFloatParam(w, r, "maxLon")
	if !ok {
		return domain.GeoObjectFilter{}, false
	}

	given := 0

	for _, v := range []*float64{minLat, maxLat, minLon, maxLon} {
		if v != nil {
			given++
		}
	}

	if given != 0 && given != 4 {
		http.Error(w, "minLat, maxLat, minLon, and maxLon must be given together", http.StatusBadRequest)
		return domain.GeoObjectFilter{}, false
	}

	return domain.GeoObjectFilter{
		Name:         r.URL.Query().Get("name"),
		ExternalID:   r.URL.Query().Get("externalId"),
		Street:       r.URL.Query().Get("street"),
		Postcode:     r.URL.Query().Get("postcode"),
		City:         r.URL.Query().Get("city"),
		CityDistrict: r.URL.Query().Get("cityDistrict"),
		CreatedBy:    r.URL.Query().Get("createdBy"),
		MinLat:       minLat,
		MaxLat:       maxLat,
		MinLon:       minLon,
		MaxLon:       maxLon,
	}, true
}

// GeoObjectsListHandler serves GET /maps/{id}/version/{version}/geo-objects.
func GeoObjectsListHandler(st *postgres.Store) http.HandlerFunc {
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

		filter, ok := geoObjectFilterFromQuery(w, r)
		if !ok {
			return
		}

		objs, err := st.ListGeoObjects(r.Context(), mapID, version, filter)
		if err != nil {
			http.Error(w, "failed to list geo objects", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, objs)
	}
}

// GeoObjectCreateHandler serves POST /maps/{id}/version/{version}/geo-objects.
// It requires can_edit_geo_objects, which is separate from can_edit so it can
// be granted without editing the map itself.
func GeoObjectCreateHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapPermission(w, r, st, mapID, access.ActionEditGeoObjects) {
			return
		}

		if !requireNotSynced(w, r, st, mapID) {
			return
		}

		version, ok := resolveVersionSegment(w, r, st, mapID, r.PathValue("version"))
		if !ok {
			return
		}

		req, ok := decodeGeoObjectRequest(w, r)
		if !ok {
			return
		}

		g, err := st.CreateGeoObject(r.Context(), mapID, version, req.input(auth.UsernameFromContext(r.Context())))
		if err != nil {
			if errors.Is(err, domain.ErrGeoObjectGroupInvalid) {
				http.Error(w, "unknown geo object group", http.StatusBadRequest)
				return
			}

			writeStoreError(w, err, domain.ErrGeoObjectInvalid, http.StatusBadRequest, "map or version does not exist", "failed to create geo object")

			return
		}

		auditlog.Record(r, st, auditlog.GeoObject("create", mapID, version, g.UUID, fmt.Sprintf("name=%q", g.Name)))

		httputil.WriteJSON(w, http.StatusCreated, g)
	}
}

// getScopedGeoObject answers 404 for an object of another map or version,
// keeping the URL's scoping honest even though the uuid alone is the primary
// key.
func getScopedGeoObject(w http.ResponseWriter, r *http.Request, st *postgres.Store, mapID uuid.UUID, version string, id uuid.UUID) (g domain.GeoObjectRecord, ok bool) {
	g, err := st.GetGeoObject(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, domain.ErrGeoObjectNotFound, http.StatusNotFound, "geo object not found", "failed to get geo object")
		return domain.GeoObjectRecord{}, false
	}

	if g.MapUUID != mapID || g.Version != version {
		http.Error(w, "geo object not found", http.StatusNotFound)
		return domain.GeoObjectRecord{}, false
	}

	return g, true
}

// GeoObjectGetHandler serves GET
// /maps/{id}/version/{version}/geo-objects/{objectId}.
func GeoObjectGetHandler(st *postgres.Store) http.HandlerFunc {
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

		id, ok := httputil.PathUUID(w, r, "objectId", "geo object id")
		if !ok {
			return
		}

		g, ok := getScopedGeoObject(w, r, st, mapID, version, id)
		if ok {
			httputil.WriteJSON(w, http.StatusOK, g)
		}
	}
}

// GeoObjectUpdateHandler serves PUT
// /maps/{id}/version/{version}/geo-objects/{objectId}.
func GeoObjectUpdateHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mapID, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapPermission(w, r, st, mapID, access.ActionEditGeoObjects) {
			return
		}

		if !requireNotSynced(w, r, st, mapID) {
			return
		}

		version, ok := resolveVersionSegment(w, r, st, mapID, r.PathValue("version"))
		if !ok {
			return
		}

		id, ok := httputil.PathUUID(w, r, "objectId", "geo object id")
		if !ok {
			return
		}

		req, ok := decodeGeoObjectRequest(w, r)
		if !ok {
			return
		}

		g, err := st.UpdateGeoObject(r.Context(), mapID, version, id, req.input(auth.UsernameFromContext(r.Context())))
		if err != nil {
			if errors.Is(err, domain.ErrGeoObjectGroupInvalid) {
				http.Error(w, "unknown geo object group", http.StatusBadRequest)
				return
			}

			writeStoreError(w, err, domain.ErrGeoObjectNotFound, http.StatusNotFound, "geo object not found", "failed to update geo object")

			return
		}

		auditlog.Record(r, st, auditlog.GeoObject("update", mapID, version, g.UUID, fmt.Sprintf("name=%q", g.Name)))

		httputil.WriteJSON(w, http.StatusOK, g)
	}
}

// GeoObjectDeleteHandler serves DELETE
// /maps/{id}/version/{version}/geo-objects/{objectId}.
func GeoObjectDeleteHandler(st *postgres.Store) http.HandlerFunc {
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

		version, ok := resolveVersionSegment(w, r, st, mapID, r.PathValue("version"))
		if !ok {
			return
		}

		id, ok := httputil.PathUUID(w, r, "objectId", "geo object id")
		if !ok {
			return
		}

		if err := st.DeleteGeoObject(r.Context(), mapID, version, id); err != nil {
			writeStoreError(w, err, domain.ErrGeoObjectNotFound, http.StatusNotFound, "geo object not found", "failed to delete geo object")
			return
		}

		auditlog.Record(r, st, auditlog.GeoObject("delete", mapID, version, id, ""))

		w.WriteHeader(http.StatusNoContent)
	}
}
