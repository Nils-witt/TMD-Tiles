package webserver

import (
	"errors"
	"fmt"
	"net/http"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"
)

type userRequest struct {
	Username            string `json:"username"`
	Password            string `json:"password"`
	CanCreate           bool   `json:"canCreate"`
	CanEdit             bool   `json:"canEdit"`
	CanDelete           bool   `json:"canDelete"`
	CanEditGeoObjects   bool   `json:"canEditGeoObjects"`
	CanDeleteGeoObjects bool   `json:"canDeleteGeoObjects"`
	CanViewAll          bool   `json:"canViewAll"`
	CanViewAllVersions  bool   `json:"canViewAllVersions"`
	IsAdmin             bool   `json:"isAdmin"`
}

func (req userRequest) permissions() store.Permissions {
	return store.Permissions{
		CanCreate:           req.CanCreate,
		CanEdit:             req.CanEdit,
		CanDelete:           req.CanDelete,
		CanEditGeoObjects:   req.CanEditGeoObjects,
		CanDeleteGeoObjects: req.CanDeleteGeoObjects,
		CanViewAll:          req.CanViewAll,
		CanViewAllVersions:  req.CanViewAllVersions,
		IsAdmin:             req.IsAdmin,
	}
}

func userFilterFromQuery(w http.ResponseWriter, r *http.Request) (filter store.UserFilter, ok bool) {
	isAdmin, ok := httputil.QueryBoolParam(w, r, "isAdmin")
	if !ok {
		return store.UserFilter{}, false
	}

	canCreate, ok := httputil.QueryBoolParam(w, r, "canCreate")
	if !ok {
		return store.UserFilter{}, false
	}

	canEdit, ok := httputil.QueryBoolParam(w, r, "canEdit")
	if !ok {
		return store.UserFilter{}, false
	}

	canDelete, ok := httputil.QueryBoolParam(w, r, "canDelete")
	if !ok {
		return store.UserFilter{}, false
	}

	canEditGeoObjects, ok := httputil.QueryBoolParam(w, r, "canEditGeoObjects")
	if !ok {
		return store.UserFilter{}, false
	}

	canDeleteGeoObjects, ok := httputil.QueryBoolParam(w, r, "canDeleteGeoObjects")
	if !ok {
		return store.UserFilter{}, false
	}

	canViewAll, ok := httputil.QueryBoolParam(w, r, "canViewAll")
	if !ok {
		return store.UserFilter{}, false
	}

	canViewAllVersions, ok := httputil.QueryBoolParam(w, r, "canViewAllVersions")
	if !ok {
		return store.UserFilter{}, false
	}

	return store.UserFilter{
		Search:              r.URL.Query().Get("search"),
		IsAdmin:             isAdmin,
		CanCreate:           canCreate,
		CanEdit:             canEdit,
		CanDelete:           canDelete,
		CanEditGeoObjects:   canEditGeoObjects,
		CanDeleteGeoObjects: canDeleteGeoObjects,
		CanViewAll:          canViewAll,
		CanViewAllVersions:  canViewAllVersions,
	}, true
}

// UsersListHandler serves GET /users to any authenticated user, so map owners
// can pick whom to grant or transfer to.
func UsersListHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter, ok := userFilterFromQuery(w, r)
		if !ok {
			return
		}

		users, err := st.ListUsers(r.Context(), filter)
		if err != nil {
			http.Error(w, "failed to list users", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, users)
	}
}

// UserCreateHandler serves POST /users (admin-only).
func UserCreateHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req userRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if req.Username == "" || req.Password == "" {
			http.Error(w, "username and password are required", http.StatusBadRequest)
			return
		}

		u, err := st.CreateUser(r.Context(), req.Username, req.Password, req.permissions())
		if err != nil {
			writeStoreError(w, err, store.ErrUserExists, http.StatusConflict, "user already exists", "failed to create user")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityUser, "create", u.Username, fmt.Sprintf("isAdmin=%v", u.IsAdmin)))

		httputil.WriteJSON(w, http.StatusCreated, u)
	}
}

// UserUpdateHandler serves PUT /users/{username} (admin-only).
func UserUpdateHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		var req userRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		u, err := st.UpdateUser(r.Context(), username, req.permissions(), req.Password)
		if err != nil {
			writeStoreError(w, err, store.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to update user")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityUser, "update", u.Username, fmt.Sprintf("isAdmin=%v passwordChanged=%v", u.IsAdmin, req.Password != "")))

		httputil.WriteJSON(w, http.StatusOK, u)
	}
}

// UserDeleteHandler serves DELETE /users/{username} (admin-only). Admins can't
// delete themselves.
func UserDeleteHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		if username == auth.UsernameFromContext(r.Context()) {
			http.Error(w, "cannot delete your own account", http.StatusBadRequest)
			return
		}

		if err := st.DeleteUser(r.Context(), username); err != nil {
			if errors.Is(err, store.ErrUserOwnsMaps) {
				http.Error(w, "user still owns one or more maps; transfer ownership first", http.StatusConflict)
				return
			}

			writeStoreError(w, err, store.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to delete user")

			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityUser, "delete", username, ""))

		w.WriteHeader(http.StatusNoContent)
	}
}
