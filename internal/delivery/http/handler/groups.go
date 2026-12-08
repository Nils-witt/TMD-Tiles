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

type groupRequest struct {
	Name                string `json:"name"`
	CanCreate           bool   `json:"canCreate"`
	CanEdit             bool   `json:"canEdit"`
	CanDelete           bool   `json:"canDelete"`
	CanEditGeoObjects   bool   `json:"canEditGeoObjects"`
	CanDeleteGeoObjects bool   `json:"canDeleteGeoObjects"`
	CanViewAll          bool   `json:"canViewAll"`
	CanViewAllVersions  bool   `json:"canViewAllVersions"`
	IsAdmin             bool   `json:"isAdmin"`
	OIDCGroupClaim      string `json:"oidcGroupClaim"`
}

func (req groupRequest) permissions() domain.Permissions {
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

func groupFilterFromQuery(r *http.Request) domain.GroupFilter {
	return domain.GroupFilter{Search: r.URL.Query().Get("search")}
}

// GroupsListHandler serves GET /groups (admin-only): every group with what it
// grants. Map owners use GroupDirectoryHandler instead.
func GroupsListHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		groups, err := st.ListGroups(r.Context(), groupFilterFromQuery(r))
		if err != nil {
			http.Error(w, "failed to list groups", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, groups)
	}
}

// GroupDirectoryHandler serves GET /groups/directory: every group's id and
// name, sorted by name and without what it grants, for admins and map owners
// to pick whom to share a map with (see requireMapSharer).
func GroupDirectoryHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireMapSharer(w, r, st) {
			return
		}

		groups, err := st.ListGroupNames(r.Context())
		if err != nil {
			http.Error(w, "failed to list groups", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, groups)
	}
}

// GroupGetHandler serves GET /groups/{id} (admin-only).
func GroupGetHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "group id")
		if !ok {
			return
		}

		g, err := st.GetGroup(r.Context(), id)
		if err != nil {
			writeStoreError(w, err, domain.ErrGroupNotFound, http.StatusNotFound, "group not found", "failed to get group")
			return
		}

		httputil.WriteJSON(w, http.StatusOK, g)
	}
}

// GroupCreateHandler serves POST /groups (admin-only).
func GroupCreateHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req groupRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if req.Name == "" {
			http.Error(w, "name is required", http.StatusBadRequest)
			return
		}

		g, err := st.CreateGroup(r.Context(), req.Name, req.permissions(), req.OIDCGroupClaim, auth.UsernameFromContext(r.Context()))
		if err != nil {
			writeStoreError(w, err, domain.ErrGroupExists, http.StatusConflict, "group already exists", "failed to create group")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityGroup, "create", g.ID.String(), fmt.Sprintf("name=%s isAdmin=%v", g.Name, g.IsAdmin)))

		httputil.WriteJSON(w, http.StatusCreated, g)
	}
}

// GroupUpdateHandler serves PUT /groups/{id} (admin-only).
func GroupUpdateHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "group id")
		if !ok {
			return
		}

		var req groupRequest
		if !httputil.DecodeJSON(w, r, &req) {
			return
		}

		if req.Name == "" {
			http.Error(w, "name is required", http.StatusBadRequest)
			return
		}

		g, err := st.UpdateGroup(r.Context(), id, req.Name, req.permissions(), req.OIDCGroupClaim, auth.UsernameFromContext(r.Context()))
		if err != nil {
			if errors.Is(err, domain.ErrGroupExists) {
				http.Error(w, "group already exists", http.StatusConflict)
				return
			}

			writeStoreError(w, err, domain.ErrGroupNotFound, http.StatusNotFound, "group not found", "failed to update group")

			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityGroup, "update", g.ID.String(), fmt.Sprintf("name=%s isAdmin=%v", g.Name, g.IsAdmin)))

		httputil.WriteJSON(w, http.StatusOK, g)
	}
}

// GroupDeleteHandler serves DELETE /groups/{id} (admin-only).
//
//nolint:dupl // structurally the same simple "delete by id" handler as SyncRemoteDeleteHandler; each entity's own delete endpoint follows this same idiom throughout the package, and a shared generic helper isn't worth the indirection for a handful of lines
func GroupDeleteHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httputil.PathUUID(w, r, "id", "group id")
		if !ok {
			return
		}

		if err := st.DeleteGroup(r.Context(), id); err != nil {
			writeStoreError(w, err, domain.ErrGroupNotFound, http.StatusNotFound, "group not found", "failed to delete group")
			return
		}

		auditlog.Record(r, st, auditlog.Admin(events.EntityGroup, "delete", id.String(), ""))

		w.WriteHeader(http.StatusNoContent)
	}
}
