package handler

import (
	"net/http"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

type mapAliasRequest struct {
	Version string `json:"version"`
}

// validateAliasName rejects "current" and numeric names, which would be
// ambiguous with real versions.
func validateAliasName(w http.ResponseWriter, alias string) bool {
	if alias == "" {
		http.Error(w, "alias is required", http.StatusBadRequest)
		return false
	}

	if alias == currentVersionKeyword {
		http.Error(w, `alias may not be "current" (reserved keyword)`, http.StatusBadRequest)
		return false
	}

	if tilearchive.NumericSegmentRE.MatchString(alias) {
		http.Error(w, "alias may not be purely numeric (would be ambiguous with a real version)", http.StatusBadRequest)
		return false
	}

	return true
}

// MapAliasesListHandler serves GET /maps/{id}/aliases. Aliases aren't
// admin-only: changing one requires can_edit, like editing currentVersion.
func MapAliasesListHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if _, ok := getViewableMap(w, r, st, id); !ok {
			return
		}

		aliases, err := st.ListMapVersionAliases(r.Context(), id)
		if err != nil {
			http.Error(w, "failed to list aliases", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, aliases)
	}
}

// MapAliasGetHandler serves GET /maps/{id}/aliases/{alias}.
func MapAliasGetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if _, ok := getViewableMap(w, r, st, id); !ok {
			return
		}

		alias := r.PathValue("alias")

		version, err := st.GetMapVersionAlias(r.Context(), id, alias)
		if err != nil {
			writeStoreError(w, err, domain.ErrMapVersionAliasNotFound, http.StatusNotFound, "alias not found", "failed to get alias")
			return
		}

		httputil.WriteJSON(w, http.StatusOK, domain.MapVersionAlias{Alias: alias, Version: version})
	}
}

// MapAliasSetHandler serves PUT /maps/{id}/aliases/{alias}.
func MapAliasSetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapPermission(w, r, st, id, access.ActionEditMap) {
			return
		}

		if !requireNotSynced(w, r, st, id) {
			return
		}

		alias := r.PathValue("alias")
		if !validateAliasName(w, alias) {
			return
		}

		var req mapAliasRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if req.Version == "" {
			http.Error(w, "version is required", http.StatusBadRequest)
			return
		}

		a, err := st.SetMapVersionAlias(r.Context(), id, alias, req.Version, auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, domain.ErrMapVersionAliasInvalid, http.StatusBadRequest, "map or version does not exist", "failed to set alias")
			return
		}

		auditlog.Record(r, st, auditlog.MapAlias("update", id, alias, "version="+req.Version))

		httputil.WriteJSON(w, http.StatusOK, a)
	}
}

// MapAliasDeleteHandler serves DELETE /maps/{id}/aliases/{alias}.
func MapAliasDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "map id")
		if !ok {
			return
		}

		if !requireMapPermission(w, r, st, id, access.ActionEditMap) {
			return
		}

		if !requireNotSynced(w, r, st, id) {
			return
		}

		alias := r.PathValue("alias")

		if err := st.DeleteMapVersionAlias(r.Context(), id, alias); err != nil {
			http.Error(w, "failed to delete alias", http.StatusInternalServerError)
			return
		}

		auditlog.Record(r, st, auditlog.MapAlias("delete", id, alias, ""))

		w.WriteHeader(http.StatusNoContent)
	}
}
