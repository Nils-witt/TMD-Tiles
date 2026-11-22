package router

import (
	"net/http"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/auth/oidc"
	"nilswitt.dev/tileserve-go/internal/mcpserver"
	"nilswitt.dev/tileserve-go/internal/webserver"
	"nilswitt.dev/tileserve-go/internal/webserver/auditlog"
)

func (r *routes) register() {
	mux, st := r.mux, r.Store

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/version", webserver.VersionHandler(r.InstanceName, r.ServerUUID, r.addressServerAvailable))
	mux.HandleFunc("/refresh", auth.RefreshHandler(r.JWTSecret, st, r.SessionLifetimes))
	mux.HandleFunc("/logout", auth.LogoutHandler(st))
	mux.HandleFunc("/login/oidc", oidc.LoginHandler(r.OIDC))
	mux.HandleFunc("/login/oidc/callback", oidc.CallbackHandler(r.OIDC, r.JWTSecret, st, r.SessionLifetimes))
	mux.HandleFunc("/login/oidc/backchannel-logout", oidc.BackchannelLogoutHandler(r.OIDC, r.Logouts))

	// The unpinned "/" catches "/", "/login", "/ui" and deep links without
	// shadowing any more specific route. It must not be "GET /": against routes
	// registered without a method (e.g. /healthz), that is more specific in
	// method but less in path, an ambiguity ServeMux rejects at startup.
	mux.Handle("/", r.SPA)

	r.registerServiceRoutes()
	r.registerMapRoutes()
	r.registerVersionRoutes()
	r.registerTileFileRoutes()
	r.registerAdminRoutes()
}

func (r *routes) registerMapRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /maps", r.guardAuth(webserver.MapsListHandler(st)))
	mux.Handle("POST /maps", r.guardAuth(webserver.MapCreateHandler(st)))

	mux.Handle("GET /maps/{id}", r.guardAuth(webserver.GetMapHandler(st)))
	mux.Handle("PUT /maps/{id}", r.guardAuth(webserver.UpdateMapHandler(st, r.AddressServer != nil)))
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

// mux_precedence_test.go locks in that these win over the wildcard tile-file
// route; keep it in sync when adding one.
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

func (r *routes) registerLayerRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /maps/{id}/version/{version}/layers", r.guardAuth(webserver.MapLayersListHandler(st)))
	mux.Handle("GET /maps/{id}/version/{version}/layers/{name}", r.guardAuth(webserver.MapLayerGetHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/layers/{name}", r.guardAuth(webserver.MapLayerPutHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/layers/{name}/color", r.guardAuth(webserver.MapLayerColorPutHandler(st)))
	mux.Handle("DELETE /maps/{id}/version/{version}/layers/{name}", r.guardAuth(webserver.MapLayerDeleteHandler(st)))
}

func (r *routes) registerGeoObjectGroupRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /maps/{id}/version/{version}/geo-object-groups", r.guardAuth(webserver.GeoObjectGroupsListHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/geo-object-groups/{name}", r.guardAuth(webserver.GeoObjectGroupPutHandler(st)))
	mux.Handle("PUT /maps/{id}/version/{version}/geo-object-groups/{name}/color", r.guardAuth(webserver.GeoObjectGroupColorPutHandler(st)))
	mux.Handle("DELETE /maps/{id}/version/{version}/geo-object-groups/{name}", r.guardAuth(webserver.GeoObjectGroupDeleteHandler(st)))
}

// registerTileFileRoutes uses checkAuth, as tiles may be served anonymously.
// The patterns leave the method unpinned so they don't clash with
// "DELETE /maps/{id}/version/{version}"; the handler itself answers only GET
// and HEAD. The exact pattern keeps a request without a file a 404 instead of
// the redirect a lone "..." wildcard would trigger.
func (r *routes) registerTileFileRoutes() {
	serveTile := r.checkAuth(webserver.ServeMapVersionFileHandler(r.Store, r.DataRoot, r.AnonymousTileAccess))
	r.mux.Handle("/maps/{id}/version/{version}", serveTile)
	r.mux.Handle("/maps/{id}/version/{version}/{filepath...}", serveTile)
}

func (r *routes) registerAdminRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /users", r.guardAdmin(webserver.UsersListHandler(st)))
	mux.Handle("GET /users/directory", r.guardAuth(webserver.UserDirectoryHandler(st)))
	mux.Handle("PUT /users/{username}", r.guardAdmin(webserver.UserUpdateHandler(st)))
	mux.Handle("DELETE /users/{username}", r.guardAdmin(webserver.UserDeleteHandler(st)))

	mux.Handle("GET /groups", r.guardAdmin(webserver.GroupsListHandler(st)))
	mux.Handle("GET /groups/directory", r.guardAuth(webserver.GroupDirectoryHandler(st)))
	mux.Handle("POST /groups", r.guardAdmin(webserver.GroupCreateHandler(st)))
	mux.Handle("GET /groups/{id}", r.guardAdmin(webserver.GroupGetHandler(st)))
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
	mux.Handle("POST /sync/remotes", r.guardAdmin(webserver.SyncRemoteCreateHandler(st, r.SyncManager, r.SyncAllowHTTP)))
	mux.Handle("GET /sync/remotes/{id}", r.guardAdmin(webserver.SyncRemoteGetHandler(st)))
	mux.Handle("PUT /sync/remotes/{id}", r.guardAdmin(webserver.SyncRemoteUpdateHandler(st, r.SyncAllowHTTP)))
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

func (r *routes) registerServiceRoutes() {
	r.mux.Handle("GET /openapi.yaml", webserver.OpenAPIHandler())
	r.mux.Handle("GET /ws", r.guardAuth(webserver.WebSocketHandler(r.Store, r.Hub, r.CORSAllowedOrigins)))
	r.mux.Handle("GET /address-search", r.guardAuth(webserver.AddressSearchHandler(r.addressSearcher())))
	r.mux.Handle("GET /address-reverse", r.guardAuth(webserver.AddressReverseHandler(r.addressReverseGeocoder())))
	r.registerMCPRoutes()
	r.registerAPITokenRoutes()
}

// The /mcp request is authenticated once by an MCP token, so its REST handlers
// run unwrapped (see mcpHandlers). Its method is unpinned so a GET gets the MCP
// handler's 405 rather than the SPA. The token routes take only regular tokens,
// so an MCP token can't mint more.
func (r *routes) registerMCPRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("/mcp", auth.MCPTokenMiddleware(st, mcpserver.NewHandler(r.mcpHandlers())))

	mux.Handle("GET /mcp-tokens", r.guardAuth(webserver.MCPTokensListHandler(st)))
	mux.Handle("POST /mcp-tokens", r.guardAuth(webserver.MCPTokenCreateHandler(st)))
	mux.Handle("DELETE /mcp-tokens/{id}", r.guardAuth(webserver.MCPTokenDeleteHandler(st)))
	mux.Handle("GET /users/{username}/mcp-tokens", r.guardAdmin(webserver.UserMCPTokensListHandler(st)))
	mux.Handle("DELETE /users/{username}/mcp-tokens/{id}", r.guardAdmin(webserver.UserMCPTokenDeleteHandler(st)))
}

// registerAPITokenRoutes: an API token itself is refused on all of them (see
// webserver.RequireAdmin and requireInteractiveCaller), so it can't mint more.
func (r *routes) registerAPITokenRoutes() {
	mux, st := r.mux, r.Store

	mux.Handle("GET /api-tokens", r.guardAuth(webserver.APITokensListHandler(st)))
	mux.Handle("POST /api-tokens", r.guardAuth(webserver.APITokenCreateHandler(st)))
	mux.Handle("DELETE /api-tokens/{id}", r.guardAuth(webserver.APITokenDeleteHandler(st)))
	mux.Handle("GET /users/{username}/api-tokens", r.guardAdmin(webserver.UserAPITokensListHandler(st)))
	mux.Handle("POST /users/{username}/api-tokens", r.guardAdmin(webserver.UserAPITokenCreateHandler(st)))
	mux.Handle("DELETE /users/{username}/api-tokens/{id}", r.guardAdmin(webserver.UserAPITokenDeleteHandler(st)))
}

// mcpHandlers keeps the admin-only gate on deleting a version, which the REST
// route applies at registration.
func (r *routes) mcpHandlers() mcpserver.Handlers {
	st, dataRoot := r.Store, r.DataRoot

	return mcpserver.Handlers{
		ListMaps:    webserver.MapsListHandler(st),
		CreateMap:   webserver.MapCreateHandler(st),
		GetMap:      webserver.GetMapHandler(st),
		UpdateMap:   webserver.UpdateMapHandler(st, r.AddressServer != nil),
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

// addressServerAvailable reports whether the address server can be used now:
// it is configured, or service discovery has found it.
func (r *routes) addressServerAvailable() bool {
	return r.AddressServer != nil && r.AddressServer.Configured()
}

// addressSearcher keeps a nil *addresssync.Client from becoming a non-nil
// interface.
func (r *routes) addressSearcher() webserver.AddressSearcher {
	if r.AddressServer == nil {
		return nil
	}

	return r.AddressServer
}

// addressReverseGeocoder keeps a nil *addresssync.Client from becoming a
// non-nil interface.
func (r *routes) addressReverseGeocoder() webserver.AddressReverseGeocoder {
	if r.AddressServer == nil {
		return nil
	}

	return r.AddressServer
}
