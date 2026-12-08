package router

import (
	"net/http"

	"nilswitt.dev/tmd-kit/buildinfo"

	"nilswitt.dev/tmd-tiles/internal/auth"
	"nilswitt.dev/tmd-tiles/internal/auth/oidc"
	"nilswitt.dev/tmd-tiles/internal/mcpserver"
	"nilswitt.dev/tmd-tiles/internal/webserver"
	"nilswitt.dev/tmd-tiles/internal/webserver/auditlog"
)

func (r *routes) register() {
	st := r.Store

	// /healthz answers like tmd-kit's /health until the runtime interface
	// phase removes it.
	r.public.any("/healthz", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	r.public.any("/version", webserver.VersionHandler(buildinfo.Get(), r.InstanceName, r.ServerUUID, r.addressServerAvailable))
	r.public.any("/refresh", auth.RefreshHandler(r.JWTSecret, st, r.SessionLifetimes))
	r.public.any("/logout", auth.LogoutHandler(st))
	r.public.any("/login/oidc", oidc.LoginHandler(r.OIDC))
	r.public.any("/login/oidc/callback", oidc.CallbackHandler(r.OIDC, r.JWTSecret, st, r.SessionLifetimes))
	r.public.any("/login/oidc/backchannel-logout", oidc.BackchannelLogoutHandler(r.Logouts))

	r.registerServiceRoutes()
	r.registerMapRoutes()
	r.registerVersionRoutes()
	r.registerTileFileRoutes()
	r.registerAdminRoutes()
}

func (r *routes) registerMapRoutes() {
	st := r.Store

	r.authed.get("/maps", webserver.MapsListHandler(st))
	r.authed.post("/maps", webserver.MapCreateHandler(st))

	r.authed.get("/maps/:id", webserver.GetMapHandler(st))
	r.authed.put("/maps/:id", webserver.UpdateMapHandler(st, r.AddressServer != nil))
	r.authed.delete("/maps/:id", webserver.DeleteMapHandler(st, r.DataRoot))

	r.authed.post("/maps/:id/upload", webserver.UploadMapVersionHandler(st, r.DataRoot, r.ArchivePerms))
	r.authed.post("/maps/:id/copy", webserver.MapCopyHandler(st, r.DataRoot, r.ArchivePerms))
	r.authed.get("/maps/:id/versions", webserver.MapVersionsHandler(st))

	r.authed.get("/maps/:id/permissions", webserver.MapPermissionsListHandler(st))
	r.authed.put("/maps/:id/permissions/:username", webserver.MapPermissionSetHandler(st))
	r.authed.delete("/maps/:id/permissions/:username", webserver.MapPermissionDeleteHandler(st))

	r.authed.get("/maps/:id/group-permissions", webserver.GroupMapPermissionsListHandler(st))
	r.authed.put("/maps/:id/group-permissions/:groupId", webserver.GroupMapPermissionSetHandler(st))
	r.authed.delete("/maps/:id/group-permissions/:groupId", webserver.GroupMapPermissionDeleteHandler(st))

	r.authed.get("/maps/:id/aliases", webserver.MapAliasesListHandler(st))
	r.authed.get("/maps/:id/aliases/:alias", webserver.MapAliasGetHandler(st))
	r.authed.put("/maps/:id/aliases/:alias", webserver.MapAliasSetHandler(st))
	r.authed.delete("/maps/:id/aliases/:alias", webserver.MapAliasDeleteHandler(st))

	r.authed.get("/maps/:id/owner", webserver.MapOwnerGetHandler(st))
	r.authed.put("/maps/:id/owner", webserver.MapOwnerSetHandler(st))
}

// route_precedence_test.go locks in that these win over the tile-file
// fallback; keep it in sync when adding one.
func (r *routes) registerVersionRoutes() {
	st := r.Store

	r.admin.delete("/maps/:id/version/:version", webserver.MapVersionDeleteHandler(st, r.DataRoot))
	r.authed.get("/maps/:id/version/:version/bounds", webserver.MapVersionBoundsHandler(st, r.DataRoot))
	r.authed.get("/maps/:id/version/:version/archive", webserver.MapVersionArchiveHandler(st, r.DataRoot))
	r.admin.get("/maps/:id/version/:version/download", webserver.MapVersionDownloadHandler(st, r.DataRoot))

	r.authed.get("/maps/:id/version/:version/geo-objects", webserver.GeoObjectsListHandler(st))
	r.authed.post("/maps/:id/version/:version/geo-objects", webserver.GeoObjectCreateHandler(st))
	r.authed.get("/maps/:id/version/:version/geo-objects/:objectId", webserver.GeoObjectGetHandler(st))
	r.authed.put("/maps/:id/version/:version/geo-objects/:objectId", webserver.GeoObjectUpdateHandler(st))
	r.authed.delete("/maps/:id/version/:version/geo-objects/:objectId", webserver.GeoObjectDeleteHandler(st))

	r.registerLayerRoutes()
	r.registerGeoObjectGroupRoutes()
}

func (r *routes) registerLayerRoutes() {
	st := r.Store

	r.authed.get("/maps/:id/version/:version/layers", webserver.MapLayersListHandler(st))
	r.authed.get("/maps/:id/version/:version/layers/:name", webserver.MapLayerGetHandler(st))
	r.authed.put("/maps/:id/version/:version/layers/:name", webserver.MapLayerPutHandler(st))
	r.authed.put("/maps/:id/version/:version/layers/:name/color", webserver.MapLayerColorPutHandler(st))
	r.authed.delete("/maps/:id/version/:version/layers/:name", webserver.MapLayerDeleteHandler(st))
}

func (r *routes) registerGeoObjectGroupRoutes() {
	st := r.Store

	r.authed.get("/maps/:id/version/:version/geo-object-groups", webserver.GeoObjectGroupsListHandler(st))
	r.authed.put("/maps/:id/version/:version/geo-object-groups/:name", webserver.GeoObjectGroupPutHandler(st))
	r.authed.put("/maps/:id/version/:version/geo-object-groups/:name/color", webserver.GeoObjectGroupColorPutHandler(st))
	r.authed.delete("/maps/:id/version/:version/geo-object-groups/:name", webserver.GeoObjectGroupDeleteHandler(st))
}

// registerTileFileRoutes uses checkAuth, as tiles may be served anonymously.
// Gin's tree can't hold a catch-all next to the literal sub-resources of a
// version, so only the bare version path is a route; deeper tile files reach
// the handler through the NoRoute fallback (tileOrSPA). The handler itself
// answers only GET and HEAD.
func (r *routes) registerTileFileRoutes() {
	serveTile := r.checkAuth(webserver.ServeMapVersionFileHandler(r.Store, r.DataRoot, r.AnonymousTileAccess))
	r.public.get("/maps/:id/version/:version", serveTile)
	r.engine.NoRoute(tileOrSPA(serveTile, r.SPA))
}

func (r *routes) registerAdminRoutes() {
	st := r.Store

	r.admin.get("/users", webserver.UsersListHandler(st))
	r.authed.get("/users/directory", webserver.UserDirectoryHandler(st))
	r.admin.put("/users/:username", webserver.UserUpdateHandler(st))
	r.admin.delete("/users/:username", webserver.UserDeleteHandler(st))

	r.admin.get("/groups", webserver.GroupsListHandler(st))
	r.authed.get("/groups/directory", webserver.GroupDirectoryHandler(st))
	r.admin.post("/groups", webserver.GroupCreateHandler(st))
	r.admin.get("/groups/:id", webserver.GroupGetHandler(st))
	r.admin.put("/groups/:id", webserver.GroupUpdateHandler(st))
	r.admin.delete("/groups/:id", webserver.GroupDeleteHandler(st))

	r.admin.get("/users/:username/api-keys", webserver.APIKeysListHandler(st))
	r.admin.post("/users/:username/api-keys", webserver.APIKeyCreateHandler(st))
	r.admin.delete("/users/:username/api-keys/:id", webserver.APIKeyDeleteHandler(st))
	r.admin.get("/users/:username/api-keys/:id/scopes", webserver.APIKeyScopesListHandler(st))
	r.admin.delete("/users/:username/api-keys/:id/scopes", webserver.APIKeyScopesClearHandler(st))
	r.admin.put("/users/:username/api-keys/:id/scopes/:mapId", webserver.APIKeyScopeSetHandler(st))
	r.admin.delete("/users/:username/api-keys/:id/scopes/:mapId", webserver.APIKeyScopeDeleteHandler(st))

	r.admin.get("/sync/remotes", webserver.SyncRemotesListHandler(st))
	r.admin.post("/sync/remotes", webserver.SyncRemoteCreateHandler(st, r.SyncManager, r.SyncAllowHTTP))
	r.admin.get("/sync/remotes/:id", webserver.SyncRemoteGetHandler(st))
	r.admin.put("/sync/remotes/:id", webserver.SyncRemoteUpdateHandler(st, r.SyncAllowHTTP))
	r.admin.delete("/sync/remotes/:id", webserver.SyncRemoteDeleteHandler(st))
	r.admin.post("/sync/remotes/:id/trigger", webserver.SyncRemoteTriggerHandler(st, r.SyncManager))
	r.admin.get("/sync/remotes/:id/logs", webserver.SyncRemoteLogsHandler(r.SyncManager))
	r.admin.get("/sync/remotes/:id/remote-maps", webserver.SyncRemoteRemoteMapsHandler(r.SyncManager))
	r.admin.get("/sync/remotes/:id/selected-maps", webserver.SyncRemoteSelectedMapsHandler(st))

	r.admin.post("/keys/generate", webserver.GenerateKeyPairHandler(st))
	r.admin.get("/server/public-key", webserver.ServerPublicKeyHandler(st, r.KeysDir))
	r.admin.get("/audit-logs", auditlog.AuditLogsCollectionHandler(st))
	r.admin.get("/permissions", webserver.PermissionsCollectionHandler(st))
	r.authed.get("/permissions/me", webserver.CurrentPermissionsHandler(st))
}

func (r *routes) registerServiceRoutes() {
	r.public.get("/openapi.yaml", webserver.OpenAPIHandler())
	r.authed.get("/ws", webserver.WebSocketHandler(r.Store, r.Hub, r.CORSAllowedOrigins))
	r.authed.get("/address-search", webserver.AddressSearchHandler(r.addressSearcher()))
	r.authed.get("/address-reverse", webserver.AddressReverseHandler(r.addressReverseGeocoder()))
	r.registerMCPRoutes()
	r.registerAPITokenRoutes()
}

// The /mcp request is authenticated once by an MCP token, so its REST handlers
// run unwrapped (see mcpHandlers). Its method is unpinned so a GET gets the MCP
// handler's 405 rather than the SPA. The token routes take only regular tokens,
// so an MCP token can't mint more.
func (r *routes) registerMCPRoutes() {
	st := r.Store

	r.public.any("/mcp", auth.MCPTokenMiddleware(st, mcpserver.NewHandler(r.mcpHandlers())))

	r.authed.get("/mcp-tokens", webserver.MCPTokensListHandler(st))
	r.authed.post("/mcp-tokens", webserver.MCPTokenCreateHandler(st))
	r.authed.delete("/mcp-tokens/:id", webserver.MCPTokenDeleteHandler(st))
	r.admin.get("/users/:username/mcp-tokens", webserver.UserMCPTokensListHandler(st))
	r.admin.delete("/users/:username/mcp-tokens/:id", webserver.UserMCPTokenDeleteHandler(st))
}

// registerAPITokenRoutes: an API token itself is refused on all of them (see
// webserver.RequireAdmin and requireInteractiveCaller), so it can't mint more.
func (r *routes) registerAPITokenRoutes() {
	st := r.Store

	r.authed.get("/api-tokens", webserver.APITokensListHandler(st))
	r.authed.post("/api-tokens", webserver.APITokenCreateHandler(st))
	r.authed.delete("/api-tokens/:id", webserver.APITokenDeleteHandler(st))
	r.admin.get("/users/:username/api-tokens", webserver.UserAPITokensListHandler(st))
	r.admin.post("/users/:username/api-tokens", webserver.UserAPITokenCreateHandler(st))
	r.admin.delete("/users/:username/api-tokens/:id", webserver.UserAPITokenDeleteHandler(st))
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
