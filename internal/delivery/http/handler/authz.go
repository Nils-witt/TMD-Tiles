package handler

import (
	"net/http"

	"nilswitt.dev/tmd-tiles/internal/auth"
	"nilswitt.dev/tmd-tiles/internal/httputil"
	"nilswitt.dev/tmd-tiles/internal/store"
)

// RequireAuthenticated answers 401 for an anonymous request, returning whether
// to continue.
func RequireAuthenticated(w http.ResponseWriter, r *http.Request) bool {
	if auth.UsernameFromContext(r.Context()) == "" {
		http.Error(w, "missing bearer token", http.StatusUnauthorized)
		return false
	}

	return true
}

// GetPermissionsOrFail answers 500 if the caller's permissions can't be looked
// up.
func GetPermissionsOrFail(w http.ResponseWriter, r *http.Request, st *store.Store) (perms store.Permissions, ok bool) {
	perms, err := st.GetPermissions(r.Context(), auth.UsernameFromContext(r.Context()))
	if err != nil {
		http.Error(w, "failed to check permissions", http.StatusInternalServerError)
		return store.Permissions{}, false
	}

	return perms, true
}

// RequirePermission answers 403 unless the caller's permissions satisfy
// allowed, returning whether to continue.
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

// RequireAdmin answers 403 for a non-admin, returning whether to continue.
// A request authenticated with an API key or API token is refused even if its
// user is an admin: they serve automation and sync, which never need admin
// routes, so a leaked one can't manage users, credentials or sync remotes.
func RequireAdmin(w http.ResponseWriter, r *http.Request, st *store.Store) bool {
	if auth.IsDelegatedCredential(r.Context()) {
		http.Error(w, "forbidden: api keys and api tokens can't use admin routes", http.StatusForbidden)
		return false
	}

	return RequirePermission(w, r, st, func(p store.Permissions) bool { return p.IsAdmin })
}

// requireInteractiveCaller answers 403 for an API key or API token, on the
// routes that manage credentials: one that could mint a long-lived token would
// escape its own lifetime, scope or revocation.
func requireInteractiveCaller(w http.ResponseWriter, r *http.Request) bool {
	if auth.IsDelegatedCredential(r.Context()) {
		http.Error(w, "api keys and api tokens can't manage tokens", http.StatusForbidden)
		return false
	}

	return true
}

// requireMapSharer answers 403 unless the caller is an admin or owns a map:
// only they choose whom to grant a map to, so only they need the names of all
// users and groups.
func requireMapSharer(w http.ResponseWriter, r *http.Request, st *store.Store) bool {
	perms, ok := GetPermissionsOrFail(w, r, st)
	if !ok {
		return false
	}

	if perms.IsAdmin {
		return true
	}

	owns, err := st.OwnsAnyMap(r.Context(), auth.UsernameFromContext(r.Context()))
	if err != nil {
		http.Error(w, "failed to check permissions", http.StatusInternalServerError)
		return false
	}

	if !owns {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}

	return true
}

// AdminOnly lets only admins reach h. It doesn't authenticate, so it must sit
// behind something that did: auth middleware or the MCP server.
func AdminOnly(st *store.Store, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !RequireAdmin(w, r, st) {
			return
		}

		h.ServeHTTP(w, r)
	})
}

// CurrentPermissions is the caller's account and its effective permissions.
type CurrentPermissions struct {
	// Username is the account the server resolved the caller to. The web UI
	// compares it with map owners and user rows: the provider's
	// preferred_username can differ, as an account keeps its name when the
	// provider's changes, and a taken name gets a suffix.
	Username string `json:"username"`
	store.Permissions
}

// CurrentPermissionsHandler serves GET /permissions/me: the caller's effective,
// group-merged global permissions. GET /users only shows each user's own flags.
func CurrentPermissionsHandler(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		perms, ok := GetPermissionsOrFail(w, r, st)
		if !ok {
			return
		}

		httputil.WriteJSON(w, http.StatusOK, CurrentPermissions{
			Username:    auth.UsernameFromContext(r.Context()),
			Permissions: perms,
		})
	}
}
