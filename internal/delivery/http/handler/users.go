package handler

import (
	"errors"
	"fmt"
	"net/http"

	"nilswitt.dev/tmd-tiles/internal/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/httputil"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

type userRequest struct {
	CanCreate           bool `json:"canCreate"`
	CanEdit             bool `json:"canEdit"`
	CanDelete           bool `json:"canDelete"`
	CanEditGeoObjects   bool `json:"canEditGeoObjects"`
	CanDeleteGeoObjects bool `json:"canDeleteGeoObjects"`
	CanViewAll          bool `json:"canViewAll"`
	CanViewAllVersions  bool `json:"canViewAllVersions"`
	IsAdmin             bool `json:"isAdmin"`
}

func (req userRequest) permissions() domain.Permissions {
	return domain.Permissions{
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

func userFilterFromQuery(w http.ResponseWriter, r *http.Request) (filter domain.UserFilter, ok bool) {
	isAdmin, ok := httputil.QueryBoolParam(w, r, "isAdmin")
	if !ok {
		return domain.UserFilter{}, false
	}

	canCreate, ok := httputil.QueryBoolParam(w, r, "canCreate")
	if !ok {
		return domain.UserFilter{}, false
	}

	canEdit, ok := httputil.QueryBoolParam(w, r, "canEdit")
	if !ok {
		return domain.UserFilter{}, false
	}

	canDelete, ok := httputil.QueryBoolParam(w, r, "canDelete")
	if !ok {
		return domain.UserFilter{}, false
	}

	canEditGeoObjects, ok := httputil.QueryBoolParam(w, r, "canEditGeoObjects")
	if !ok {
		return domain.UserFilter{}, false
	}

	canDeleteGeoObjects, ok := httputil.QueryBoolParam(w, r, "canDeleteGeoObjects")
	if !ok {
		return domain.UserFilter{}, false
	}

	canViewAll, ok := httputil.QueryBoolParam(w, r, "canViewAll")
	if !ok {
		return domain.UserFilter{}, false
	}

	canViewAllVersions, ok := httputil.QueryBoolParam(w, r, "canViewAllVersions")
	if !ok {
		return domain.UserFilter{}, false
	}

	return domain.UserFilter{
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

// UsersListHandler serves GET /users (admin-only): every account with its
// permission flags. Map owners use UserDirectoryHandler instead.
func UsersListHandler(st *postgres.Store) http.HandlerFunc {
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

// directoryUser is one entry of GET /users/directory.
type directoryUser struct {
	Username string `json:"username"`
}

// UserDirectoryHandler serves GET /users/directory: every username, sorted and
// without permissions, for admins and map owners to pick whom to share a map
// with (see requireMapSharer).
func UserDirectoryHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireMapSharer(w, r, st) {
			return
		}

		usernames, err := st.ListUsernames(r.Context())
		if err != nil {
			http.Error(w, "failed to list users", http.StatusInternalServerError)
			return
		}

		users := make([]directoryUser, 0, len(usernames))
		for _, u := range usernames {
			users = append(users, directoryUser{Username: u})
		}

		httputil.WriteJSON(w, http.StatusOK, users)
	}
}

// UserUpdateHandler serves PUT /users/{username} (admin-only).
func UserUpdateHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		var req userRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		u, err := st.UpdateUser(r.Context(), username, req.permissions())
		if err != nil {
			writeStoreError(w, err, domain.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to update user")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityUser, "update", u.Username, fmt.Sprintf("isAdmin=%v", u.IsAdmin)))

		httputil.WriteJSON(w, http.StatusOK, u)
	}
}

// UserDeleteHandler serves DELETE /users/{username} (admin-only). Admins can't
// delete themselves.
func UserDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PathValue("username")

		if username == auth.UsernameFromContext(r.Context()) {
			http.Error(w, "cannot delete your own account", http.StatusBadRequest)
			return
		}

		if err := st.DeleteUser(r.Context(), username); err != nil {
			if errors.Is(err, domain.ErrUserOwnsMaps) {
				http.Error(w, "user still owns one or more maps; transfer ownership first", http.StatusConflict)
				return
			}

			writeStoreError(w, err, domain.ErrUserNotFound, http.StatusNotFound, "user not found", "failed to delete user")

			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityUser, "delete", username, ""))

		w.WriteHeader(http.StatusNoContent)
	}
}
