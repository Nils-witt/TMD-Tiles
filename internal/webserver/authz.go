package webserver

import (
	"net/http"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
)

// RequireAuthenticated rejects a request with no authenticated user with a
// 401. It returns true when the caller may continue.
func RequireAuthenticated(w http.ResponseWriter, r *http.Request) bool {
	if auth.UsernameFromContext(r.Context()) == "" {
		http.Error(w, "missing bearer token", http.StatusUnauthorized)
		return false
	}

	return true
}

// GetPermissionsOrFail looks up the authenticated caller's permissions,
// writing a 500 response and returning ok=false on failure.
func GetPermissionsOrFail(w http.ResponseWriter, r *http.Request, st *store.Store) (perms store.Permissions, ok bool) {
	perms, err := st.GetPermissions(r.Context(), auth.UsernameFromContext(r.Context()))
	if err != nil {
		http.Error(w, "failed to check permissions", http.StatusInternalServerError)
		return store.Permissions{}, false
	}

	return perms, true
}

// RequirePermission rejects a request whose caller's permissions don't
// satisfy allowed with a 403 (or a 500 if permissions can't be checked). It
// returns true when the caller may continue.
func RequirePermission(w http.ResponseWriter, r *http.Request, st *store.Store, allowed func(store.Permissions) bool) bool {
	perms, ok := GetPermissionsOrFail(w, r, st)
	if !ok {
		return false
	}

	if !allowed(perms) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}

	return true
}

// RequireAdmin rejects a request whose caller isn't an admin with a 403. It
// returns true when the caller may continue.
func RequireAdmin(w http.ResponseWriter, r *http.Request, st *store.Store) bool {
	return RequirePermission(w, r, st, func(p store.Permissions) bool { return p.IsAdmin })
}

// AdminOnly wraps h so that only an admin reaches it; anyone else gets
// RequireAdmin's 403. It doesn't authenticate the request itself, so it
// must sit behind something that did: auth middleware on a public route,
// or the MCP server, whose tools reach their handlers already
// authenticated.
func AdminOnly(st *store.Store, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !RequireAdmin(w, r, st) {
			return
		}

		h.ServeHTTP(w, r)
	})
}

// CurrentPermissionsHandler serves GET /permissions/me: the authenticated
// caller's own effective global permissions — their personal grants OR'd
// together with those of every group they belong to (see
// Store.GetPermissions). Unlike GET /users, whose isAdmin/canEdit/... fields
// are each user's own row only, this is the one place a client can read the
// group-merged value that every server-side authorization check actually
// uses, without needing to enumerate the caller's group memberships itself.
func CurrentPermissionsHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		perms, ok := GetPermissionsOrFail(w, r, st)
		if !ok {
			return
		}

		httputil.WriteJSON(w, http.StatusOK, perms)
	}
}
