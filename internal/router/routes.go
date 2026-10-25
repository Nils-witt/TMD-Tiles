package router

import (
	"net/http"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/auth/oidc"
	"nilswitt.dev/tileserve-go/internal/mcpserver"
	"nilswitt.dev/tileserve-go/internal/webserver"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"
)

// register wires up the full route table. See the mux.Handle calls below
// for the route table itself.
func (r *routes) register() {
	mux, st := r.mux, r.Store

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/version", webserver.VersionHandler(r.InstanceName, r.ServerUUID))
	mux.Handle("POST /login", auth.LoginHandler(r.JWTSecret, st, auth.NewLoginLimiter(r.TrustedProxies)))
	mux.HandleFunc("/refresh", auth.RefreshHandler(r.JWTSecret, st))
	mux.HandleFunc("/auth/methods", oidc.AuthMethodsHandler(r.OIDC != nil))

	if r.OIDC != nil {
		mux.HandleFunc("/login/oidc", oidc.LoginHandler(r.OIDC))
		mux.HandleFunc("/login/oidc/callback", oidc.CallbackHandler(r.OIDC, r.JWTSecret, st))
		mux.HandleFunc("/login/oidc/backchannel-logout", oidc.BackchannelLogoutHandler(r.OIDC, st))
	}

	// The SPA's own page (index.html, plus its JS/CSS asset chunks) is
	// public — it must be reachable before a token exists. "/" (no method)
	// is the least-specific pattern http.ServeMux can match on both path
	// and method, so it catches "/", "/login", "/ui" and any "/ui/..."
	// deep link without ever shadowing a more specific API route
	// registered elsewhere, regardless of registration order. It must stay
	// unpinned rather than "GET /": since some other routes here (e.g.
	// /healthz, /refresh) are themselves registered without a method,
	// pairing "GET /" against them is an ambiguous conflict ServeMux
	// rejects at startup — more specific in method, less specific in path,
	// and neither dominates the other.
	mux.Handle("/", r.SPA)

	r.registerServiceRoutes()
	r.registerMapRoutes()
	r.registerVersionRoutes()
	r.registerTileFileRoutes()
	r.registerAdminRoutes()
}

// registerMapRoutes wires up the routes for maps themselves and their
// map-level sub-resources: permissions, aliases and owner.
func (r *routes) registerMapRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /maps", r.guardAuth(webserver.MapsListHandler(st)))
	mux.Handle("POST /maps", r.guardAuth(webserver.MapCreateHandler(st)))

	mux.Handle("GET /maps/{id}", r.guardAuth(webserver.GetMapHandler(st)))
	mux.Handle("PUT /maps/{id}", r.guardAuth(webserver.UpdateMapHandler(st)))
	mux.Handle("DELETE /maps/{id}", r.guardAuth(webserver.DeleteMapHandler(st, r.DataRoot)))

	mux.Handle("POST /maps/{id}/upload", r.guardAuth(webserver.UploadMapVersionHandler(st, r.DataRoot, r.ArchivePerms)))
	mux.Handle("POST /maps/{id}/copy", r.guardAuth(webserver.MapCopyHandler(st, r.DataRoot, r.ArchivePerms)))
	mux.Handle("GET /maps/{id}/versions", r.guardAuth(webserver.MapVersionsHandler(st)))

	mux.Handle("GET /maps/{id}/permissions", r.guardAuth(webserver.MapPermissionsListHandler(st)))
	mux.Handle("PUT /maps/{id}/permissions/{username}", r.guardAuth(webserver.MapPermissionSetHandler(st)))
	mux.Handle("DELETE /maps/{id}/permissions/{username}", r.guardAuth(webserver.MapPermissionDeleteHandler(st)))

	mux.Handle("GET /maps/{id}/group-permissions", r.guardAuth(webserver.GroupMapPermissionsListHandler(st)))
	mux.Handle("PUT /maps/{id}/group-permissions/{groupId}", r.guardAuth(webserver.GroupMapPermissionSetHandler(st)))
	mux.Handle("DELETE /maps/{id}/group-permissions/{groupId}", r.guardAuth(webserver.GroupMapPermissionDeleteHandler(st)))

	mux.Handle("GET /maps/{id}/aliases", r.guardAuth(webserver.MapAliasesListHandler(st)))
	mux.Handle("GET /maps/{id}/aliases/{alias}", r.guardAuth(webserver.MapAliasGetHandler(st)))
	mux.Handle("PUT /maps/{id}/aliases/{alias}", r.guardAuth(webserver.MapAliasSetHandler(st)))
	mux.Handle("DELETE /maps/{id}/aliases/{alias}", r.guardAuth(webserver.MapAliasDeleteHandler(st)))

	mux.Handle("GET /maps/{id}/owner", r.guardAuth(webserver.MapOwnerGetHandler(st)))
	mux.Handle("PUT /maps/{id}/owner", r.guardAuth(webserver.MapOwnerSetHandler(st)))
}

// registerVersionRoutes wires up the literal sub-resource routes under
// /maps/{id}/version/{version}. mux_precedence_test.go locks in that these
// win over the wildcard tile-file route (registerTileFileRoutes) on the same
// path prefix; keep it in sync when adding one.
func (r *routes) registerVersionRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("DELETE /maps/{id}/version/{version}", r.guardAdmin(webserver.MapVersionDeleteHandler(st, r.DataRoot)))
	mux.Handle("GET /maps/{id}/version/{version}/bounds", r.guardAuth(webserver.MapVersionBoundsHandler(st, r.DataRoot)))
	mux.Handle("GET /maps/{id}/version/{version}/archive", r.guardAuth(webserver.MapVersionArchiveHandler(st, r.DataRoot)))
	mux.Handle("GET /maps/{id}/version/{version}/download", r.guardAdmin(webserver.MapVersionDownloadHandler(st, r.DataRoot)))

	mux.Handle("GET /maps/{id}/version/{version}/geo-objects", r.guardAuth(webserver.GeoObjectsListHandler(st)))
	mux.Handle("POST /maps/{id}/version/{version}/geo-objects", r.guardAuth(webserver.GeoObjectCreateHandler(st)))
	mux.Handle("GET /maps/{id}/version/{version}/geo-objects/{objectId}", r.guardAuth(webserver.GeoObjectGetHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/geo-objects/{objectId}", r.guardAuth(webserver.GeoObjectUpdateHandler(st)))
	mux.Handle("DELETE /maps/{id}/version/{version}/geo-objects/{objectId}", r.guardAuth(webserver.GeoObjectDeleteHandler(st)))

	r.registerLayerRoutes()
	r.registerGeoObjectGroupRoutes()
}

// registerLayerRoutes wires up the routes for the GeoJSON layers of a map
// version.
func (r *routes) registerLayerRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /maps/{id}/version/{version}/layers", r.guardAuth(webserver.MapLayersListHandler(st)))
	mux.Handle("GET /maps/{id}/version/{version}/layers/{name}", r.guardAuth(webserver.MapLayerGetHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/layers/{name}", r.guardAuth(webserver.MapLayerPutHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/layers/{name}/color", r.guardAuth(webserver.MapLayerColorPutHandler(st)))
	mux.Handle("DELETE /maps/{id}/version/{version}/layers/{name}", r.guardAuth(webserver.MapLayerDeleteHandler(st)))
}

// registerGeoObjectGroupRoutes wires up the routes for the named groups geo
// objects of a map version may belong to.
func (r *routes) registerGeoObjectGroupRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /maps/{id}/version/{version}/geo-object-groups", r.guardAuth(webserver.GeoObjectGroupsListHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/geo-object-groups/{name}", r.guardAuth(webserver.GeoObjectGroupPutHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/geo-object-groups/{name}/color", r.guardAuth(webserver.GeoObjectGroupColorPutHandler(st)))
	mux.Handle("DELETE /maps/{id}/version/{version}/geo-object-groups/{name}", r.guardAuth(webserver.GeoObjectGroupDeleteHandler(st)))
}

// registerTileFileRoutes wires up raw extracted tile file serving, the one
// route reachable without a bearer token (map.AnonymousAllowed, unless
// AnonymousTileAccess says otherwise), hence checkAuth not guardAuth. Method
// intentionally unpinned, matching prior behavior (only http.FileServer
// decides). Both patterns point at the same handler: the exact pattern
// preserves a 404 for a no-trailing-slash/no-file request instead of
// ServeMux's redirect-to-trailing-slash that a lone "..." wildcard
// registration would otherwise trigger.
func (r *routes) registerTileFileRoutes() {
	serveTile := r.checkAuth(webserver.ServeMapVersionFileHandler(r.Store, r.DataRoot, r.AnonymousTileAccess))
	r.mux.Handle("/maps/{id}/version/{version}", serveTile)
	r.mux.Handle("/maps/{id}/version/{version}/{filepath...}", serveTile)
}

// registerAdminRoutes wires up user, group, API key and sync remote
// management and the other server-wide administration routes.
func (r *routes) registerAdminRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /users", r.guardAuth(webserver.UsersListHandler(st)))
	mux.Handle("POST /users", r.guardAdmin(webserver.UserCreateHandler(st)))
	mux.Handle("PUT /users/{username}", r.guardAdmin(webserver.UserUpdateHandler(st)))
	mux.Handle("DELETE /users/{username}", r.guardAdmin(webserver.UserDeleteHandler(st)))

	mux.Handle("GET /groups", r.guardAuth(webserver.GroupsListHandler(st)))
	mux.Handle("POST /groups", r.guardAdmin(webserver.GroupCreateHandler(st)))
	mux.Handle("GET /groups/{id}", r.guardAuth(webserver.GroupGetHandler(st)))
	mux.Handle("PUT /groups/{id}", r.guardAdmin(webserver.GroupUpdateHandler(st)))
	mux.Handle("DELETE /groups/{id}", r.guardAdmin(webserver.GroupDeleteHandler(st)))

	mux.Handle("GET /users/{username}/api-keys", r.guardAdmin(webserver.APIKeysListHandler(st)))
	mux.Handle("POST /users/{username}/api-keys", r.guardAdmin(webserver.APIKeyCreateHandler(st)))
	mux.Handle("DELETE /users/{username}/api-keys/{id}", r.guardAdmin(webserver.APIKeyDeleteHandler(st)))
	mux.Handle("GET /users/{username}/api-keys/{id}/scopes", r.guardAdmin(webserver.APIKeyScopesListHandler(st)))
	mux.Handle("DELETE /users/{username}/api-keys/{id}/scopes", r.guardAdmin(webserver.APIKeyScopesClearHandler(st)))
	mux.Handle("PUT /users/{username}/api-keys/{id}/scopes/{mapId}", r.guardAdmin(webserver.APIKeyScopeSetHandler(st)))
	mux.Handle("DELETE /users/{username}/api-keys/{id}/scopes/{mapId}", r.guardAdmin(webserver.APIKeyScopeDeleteHandler(st)))

	mux.Handle("GET /sync/remotes", r.guardAdmin(webserver.SyncRemotesListHandler(st)))
	mux.Handle("POST /sync/remotes", r.guardAdmin(webserver.SyncRemoteCreateHandler(st, r.SyncManager)))
	mux.Handle("GET /sync/remotes/{id}", r.guardAdmin(webserver.SyncRemoteGetHandler(st)))
	mux.Handle("PUT /sync/remotes/{id}", r.guardAdmin(webserver.SyncRemoteUpdateHandler(st)))
	mux.Handle("DELETE /sync/remotes/{id}", r.guardAdmin(webserver.SyncRemoteDeleteHandler(st)))
	mux.Handle("POST /sync/remotes/{id}/trigger", r.guardAdmin(webserver.SyncRemoteTriggerHandler(st, r.SyncManager)))
	mux.Handle("GET /sync/remotes/{id}/logs", r.guardAdmin(webserver.SyncRemoteLogsHandler(r.SyncManager)))
	mux.Handle("GET /sync/remotes/{id}/remote-maps", r.guardAdmin(webserver.SyncRemoteRemoteMapsHandler(r.SyncManager)))
	mux.Handle("GET /sync/remotes/{id}/selected-maps", r.guardAdmin(webserver.SyncRemoteSelectedMapsHandler(st)))

	mux.Handle("POST /keys/generate", r.guardAdmin(webserver.GenerateKeyPairHandler(st)))
	mux.Handle("GET /server/public-key", r.guardAdmin(webserver.ServerPublicKeyHandler(st, r.KeysDir)))
	mux.Handle("GET /audit-logs", r.guardAdmin(auditlog.AuditLogsCollectionHandler(st)))
	mux.Handle("GET /permissions", r.guardAdmin(webserver.PermissionsCollectionHandler(st)))
	mux.Handle("GET /permissions/me", r.guardAuth(webserver.CurrentPermissionsHandler(st)))
}

// registerServiceRoutes wires up the routes that aren't about a domain entity:
// the API description, the WebSocket over which entity changes are pushed and
// the MCP server.
func (r *routes) registerServiceRoutes() {
	r.mux.Handle("GET /openapi.yaml", webserver.OpenAPIHandler())
	r.mux.Handle("GET /ws", r.guardAuth(webserver.WebSocketHandler(r.Store, r.Hub, r.CORSAllowedOrigins)))
	r.registerMCPRoutes()
}

// registerMCPRoutes wires up the MCP server and the management of the MCP
// tokens that authenticate on it. The MCP tools delegate to the REST
// handlers (see mcpHandlers), unwrapped, since the /mcp request itself is
// authenticated once, by an MCP token (auth.MCPTokenMiddleware); no other
// kind of bearer token is accepted there. See mcpserver.NewHandler. The
// /mcp method is left unpinned so that a GET (the optional SSE stream,
// unsupported by this stateless server) gets the MCP handler's 405 rather
// than the SPA.
//
// The token routes take only regular tokens (guardAuth/guardAdmin), so an
// MCP token can't be used to mint or list more of them.
func (r *routes) registerMCPRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("/mcp", auth.MCPTokenMiddleware(st, mcpserver.NewHandler(r.mcpHandlers())))

	mux.Handle("GET /mcp-tokens", r.guardAuth(webserver.MCPTokensListHandler(st)))
	mux.Handle("POST /mcp-tokens", r.guardAuth(webserver.MCPTokenCreateHandler(st)))
	mux.Handle("DELETE /mcp-tokens/{id}", r.guardAuth(webserver.MCPTokenDeleteHandler(st)))
	mux.Handle("GET /users/{username}/mcp-tokens", r.guardAdmin(webserver.UserMCPTokensListHandler(st)))
	mux.Handle("DELETE /users/{username}/mcp-tokens/{id}", r.guardAdmin(webserver.UserMCPTokenDeleteHandler(st)))
}

// mcpHandlers are the REST handlers behind the MCP tools: the same ones
// registered on the matching public routes, with the same admin-only gate
// on deleting a version, but without the auth middleware.
func (r *routes) mcpHandlers() mcpserver.Handlers {
	st, dataRoot := r.Store, r.DataRoot

	return mcpserver.Handlers{
		ListMaps:    webserver.MapsListHandler(st),
		CreateMap:   webserver.MapCreateHandler(st),
		GetMap:      webserver.GetMapHandler(st),
		UpdateMap:   webserver.UpdateMapHandler(st),
		DeleteMap:   webserver.DeleteMapHandler(st, dataRoot),
		CopyMap:     webserver.MapCopyHandler(st, dataRoot, r.ArchivePerms),
		GetMapOwner: webserver.MapOwnerGetHandler(st),
		SetMapOwner: webserver.MapOwnerSetHandler(st),

		ListMapVersions:     webserver.MapVersionsHandler(st),
		GetMapVersionBounds: webserver.MapVersionBoundsHandler(st, dataRoot),
		DeleteMapVersion:    webserver.AdminOnly(st, webserver.MapVersionDeleteHandler(st, dataRoot)),

		ListMapAliases: webserver.MapAliasesListHandler(st),
		GetMapAlias:    webserver.MapAliasGetHandler(st),
		SetMapAlias:    webserver.MapAliasSetHandler(st),
		DeleteMapAlias: webserver.MapAliasDeleteHandler(st),

		ListLayers:    webserver.MapLayersListHandler(st),
		GetLayer:      webserver.MapLayerGetHandler(st),
		PutLayer:      webserver.MapLayerPutHandler(st),
		SetLayerColor: webserver.MapLayerColorPutHandler(st),
		DeleteLayer:   webserver.MapLayerDeleteHandler(st),

		ListGeoObjects:  webserver.GeoObjectsListHandler(st),
		CreateGeoObject: webserver.GeoObjectCreateHandler(st),
		GetGeoObject:    webserver.GeoObjectGetHandler(st),
		UpdateGeoObject: webserver.GeoObjectUpdateHandler(st),
		DeleteGeoObject: webserver.GeoObjectDeleteHandler(st),

		ListGeoObjectGroups:    webserver.GeoObjectGroupsListHandler(st),
		PutGeoObjectGroup:      webserver.GeoObjectGroupPutHandler(st),
		SetGeoObjectGroupColor: webserver.GeoObjectGroupColorPutHandler(st),
		DeleteGeoObjectGroup:   webserver.GeoObjectGroupDeleteHandler(st),
	}
}
