package handler

import (
	"net/http"

	"nilswitt.dev/tmd-tiles/internal/httputil"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// PermissionsCollectionHandler serves GET /permissions (admin-only): every
// per-map grant across all maps.
func PermissionsCollectionHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		perms, err := st.ListAllMapPermissions(r.Context())
		if err != nil {
			http.Error(w, "failed to list permissions", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, perms)
	}
}
