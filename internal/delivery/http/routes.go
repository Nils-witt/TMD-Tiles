package http

import (
	"nilswitt.dev/tmd-kit/buildinfo"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/docs"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler/auditlog"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/mcpserver"
)

func (r *routes) register() {
	r.public.any("/version", handler.VersionHandler(buildinfo.Get(), r.InstanceName, r.ServerUUID, r.addressServerAvailable))
	r.public.any("/ui-config", handler.UIConfigHandler(r.UIConfig))
	r.public.any("/login/oidc/backchannel-logout", handler.BackchannelLogoutHandler(r.Logouts))

	r.registerServiceRoutes()
	r.registerMapRoutes()
	r.registerVersionRoutes()
	r.registerTileFileRoutes()
	r.registerAdminRoutes()
}

// mcpTokenScopes is nil when the server has no MCP token service: a nil
// *mcptoken.Service in the interface would not be.
func (r *routes) mcpTokenScopes() handler.MCPTokenScopes {
	if r.Tokens.MCP == nil {
		return nil
	}

	return r.Tokens.MCP
}

// registerUploadSessionRoutes registers the resumable upload of a map
// version: create a session, send chunks, complete it.
func (r *routes) registerUploadSessionRoutes() {
	st := r.Store

	r.authed.post("/maps/:id/uploads", handler.UploadSessionCreateHandler(st, r.DataRoot, r.MaxUploadBytes))
	r.authed.get("/maps/:id/uploads/:uploadId", handler.UploadSessionGetHandler(st))
	r.authed.patch("/maps/:id/uploads/:uploadId", handler.UploadSessionPatchHandler(st, r.DataRoot))
	r.authed.delete("/maps/:id/uploads/:uploadId", handler.UploadSessionDeleteHandler(st, r.DataRoot))
	r.authed.post("/maps/:id/uploads/:uploadId/complete", handler.UploadSessionCompleteHandler(st, r.DataRoot, r.ArchivePerms))
}

func (r *routes) registerMapRoutes() {
	st := r.Store

	r.authed.get("/maps", handler.MapsListHandler(st))
	r.authed.post("/maps", handler.MapCreateHandler(st, r.mcpTokenScopes()))

	r.authed.get("/maps/:id", handler.GetMapHandler(st))
	r.authed.put("/maps/:id", handler.UpdateMapHandler(st, r.AddressServer != nil))
	r.authed.delete("/maps/:id", handler.DeleteMapHandler(st, r.DataRoot))

	r.authed.post("/maps/:id/upload", handler.UploadMapVersionHandler(st, r.DataRoot, r.ArchivePerms, r.MaxUploadBytes))
	r.registerUploadSessionRoutes()
	r.authed.post("/maps/:id/copy", handler.MapCopyHandler(st, r.DataRoot, r.ArchivePerms, r.mcpTokenScopes()))
	r.authed.get("/maps/:id/versions", handler.MapVersionsHandler(st))

	r.authed.get("/maps/:id/permissions", handler.MapPermissionsListHandler(st))
	r.authed.put("/maps/:id/permissions/:username", handler.MapPermissionSetHandler(st))
	r.authed.delete("/maps/:id/permissions/:username", handler.MapPermissionDeleteHandler(st))

	r.authed.get("/maps/:id/group-permissions", handler.GroupMapPermissionsListHandler(st))
	r.authed.put("/maps/:id/group-permissions/:groupId", handler.GroupMapPermissionSetHandler(st))
	r.authed.delete("/maps/:id/group-permissions/:groupId", handler.GroupMapPermissionDeleteHandler(st))

	r.authed.get("/maps/:id/aliases", handler.MapAliasesListHandler(st))
	r.authed.get("/maps/:id/aliases/:alias", handler.MapAliasGetHandler(st))
	r.authed.put("/maps/:id/aliases/:alias", handler.MapAliasSetHandler(st))
	r.authed.delete("/maps/:id/aliases/:alias", handler.MapAliasDeleteHandler(st))

	r.authed.get("/maps/:id/owner", handler.MapOwnerGetHandler(st))
	r.authed.put("/maps/:id/owner", handler.MapOwnerSetHandler(st))
}

// route_precedence_test.go locks in that these win over the tile-file
// fallback; keep it in sync when adding one.
func (r *routes) registerVersionRoutes() {
	st := r.Store

	r.admin.delete("/maps/:id/version/:version", handler.MapVersionDeleteHandler(st, r.DataRoot))
	r.authed.get("/maps/:id/version/:version/bounds", handler.MapVersionBoundsHandler(st, r.DataRoot))
	r.authed.get("/maps/:id/version/:version/archive", handler.MapVersionArchiveHandler(st, r.DataRoot))
	r.admin.get("/maps/:id/version/:version/download", handler.MapVersionDownloadHandler(st, r.DataRoot))

	r.authed.get("/maps/:id/version/:version/geo-objects", handler.GeoObjectsListHandler(st))
	r.authed.post("/maps/:id/version/:version/geo-objects", handler.GeoObjectCreateHandler(st))
	r.authed.get("/maps/:id/version/:version/geo-objects/:objectId", handler.GeoObjectGetHandler(st))
	r.authed.put("/maps/:id/version/:version/geo-objects/:objectId", handler.GeoObjectUpdateHandler(st))
	r.authed.delete("/maps/:id/version/:version/geo-objects/:objectId", handler.GeoObjectDeleteHandler(st))

	r.registerLayerRoutes()
	r.registerGeoObjectGroupRoutes()
}

func (r *routes) registerLayerRoutes() {
	st := r.Store

	r.authed.get("/maps/:id/version/:version/layers", handler.MapLayersListHandler(st))
	r.authed.get("/maps/:id/version/:version/layers/:name", handler.MapLayerGetHandler(st))
	r.authed.put("/maps/:id/version/:version/layers/:name", handler.MapLayerPutHandler(st))
	r.authed.put("/maps/:id/version/:version/layers/:name/color", handler.MapLayerColorPutHandler(st))
	r.authed.delete("/maps/:id/version/:version/layers/:name", handler.MapLayerDeleteHandler(st))
}

func (r *routes) registerGeoObjectGroupRoutes() {
	st := r.Store

	r.authed.get("/maps/:id/version/:version/geo-object-groups", handler.GeoObjectGroupsListHandler(st))
	r.authed.put("/maps/:id/version/:version/geo-object-groups/:name", handler.GeoObjectGroupPutHandler(st))
	r.authed.put("/maps/:id/version/:version/geo-object-groups/:name/color", handler.GeoObjectGroupColorPutHandler(st))
	r.authed.delete("/maps/:id/version/:version/geo-object-groups/:name", handler.GeoObjectGroupDeleteHandler(st))
}

// registerTileFileRoutes uses checkAuth, as tiles may be served anonymously.
// Gin's tree can't hold a catch-all next to the literal sub-resources of a
// version, so only the bare version path is a route; deeper tile files reach
// the handler through the NoRoute fallback (tileOrSPA). The handler itself
// answers only GET and HEAD.
func (r *routes) registerTileFileRoutes() {
	serveTile := r.checkAuth(handler.ServeMapVersionFileHandler(r.Store, r.DataRoot, r.AnonymousTileAccess))
	routeGroup{r.engine.Group("", r.AuthFailures.Middleware())}.get("/maps/:id/version/:version", serveTile)
	r.engine.NoRoute(r.limitTiles(), tileOrSPA(serveTile, r.SPA))
}

func (r *routes) registerAdminRoutes() {
	st := r.Store

	r.admin.get("/users", handler.UsersListHandler(st))
	r.authed.get("/users/directory", handler.UserDirectoryHandler(st))
	r.admin.put("/users/:username", handler.UserUpdateHandler(st))
	r.admin.delete("/users/:username", handler.UserDeleteHandler(st))

	r.admin.get("/groups", handler.GroupsListHandler(st))
	r.authed.get("/groups/directory", handler.GroupDirectoryHandler(st))
	r.admin.post("/groups", handler.GroupCreateHandler(st))
	r.admin.get("/groups/:id", handler.GroupGetHandler(st))
	r.admin.put("/groups/:id", handler.GroupUpdateHandler(st))
	r.admin.delete("/groups/:id", handler.GroupDeleteHandler(st))

	r.admin.get("/users/:username/api-keys", handler.APIKeysListHandler(st))
	r.admin.post("/users/:username/api-keys", handler.APIKeyCreateHandler(st))
	r.admin.delete("/users/:username/api-keys/:id", handler.APIKeyDeleteHandler(st))
	r.admin.get("/users/:username/api-keys/:id/scopes", handler.APIKeyScopesListHandler(st))
	r.admin.delete("/users/:username/api-keys/:id/scopes", handler.APIKeyScopesClearHandler(st))
	r.admin.put("/users/:username/api-keys/:id/scopes/:mapId", handler.APIKeyScopeSetHandler(st))
	r.admin.delete("/users/:username/api-keys/:id/scopes/:mapId", handler.APIKeyScopeDeleteHandler(st))

	r.admin.get("/sync/remotes", handler.SyncRemotesListHandler(st))
	r.admin.post("/sync/remotes", handler.SyncRemoteCreateHandler(st, r.SyncManager, r.SyncAllowHTTP))
	r.admin.get("/sync/remotes/:id", handler.SyncRemoteGetHandler(st))
	r.admin.put("/sync/remotes/:id", handler.SyncRemoteUpdateHandler(st, r.SyncAllowHTTP))
	r.admin.delete("/sync/remotes/:id", handler.SyncRemoteDeleteHandler(st))
	r.admin.post("/sync/remotes/:id/trigger", handler.SyncRemoteTriggerHandler(st, r.SyncManager))
	r.admin.get("/sync/remotes/:id/logs", handler.SyncRemoteLogsHandler(r.SyncManager))
	r.admin.get("/sync/remotes/:id/remote-maps", handler.SyncRemoteRemoteMapsHandler(r.SyncManager))
	r.admin.get("/sync/remotes/:id/selected-maps", handler.SyncRemoteSelectedMapsHandler(st))

	r.admin.post("/keys/generate", handler.GenerateKeyPairHandler(st))
	r.admin.get("/server/public-key", handler.ServerPublicKeyHandler(st, r.KeysDir))
	r.admin.get("/audit-logs", auditlog.AuditLogsCollectionHandler(st))
	r.admin.get("/permissions", handler.PermissionsCollectionHandler(st))
	r.authed.get("/permissions/me", handler.CurrentPermissionsHandler(st))
}

func (r *routes) registerServiceRoutes() {
	r.public.get("/openapi.yaml", docs.OpenAPIHandler())
	r.socket.get("/ws", handler.WebSocketHandler(r.Store, r.Hub, r.CORSAllowedOrigins))
	r.authed.get("/address-search", handler.AddressSearchHandler(r.addressSearcher()))
	r.authed.get("/address-reverse", handler.AddressReverseHandler(r.addressReverseGeocoder()))
	r.registerMCPRoutes()
	r.registerTokenRoutes()
}

// The /mcp request is authenticated once by an MCP token, so its REST handlers
// run unwrapped (see mcpHandlers). Its method is unpinned so a GET gets the MCP
// handler's 405 rather than the SPA.
func (r *routes) registerMCPRoutes() {
	routeGroup{r.engine.Group("", r.AuthFailures.Middleware())}.any("/mcp", auth.MCPTokenMiddleware(r.MCPTokens, mcpserver.NewHandler(r.mcpHandlers())))
}

// mcpHandlers keeps the admin-only gate on deleting a version, which the REST
// route applies at registration.
func (r *routes) mcpHandlers() mcpserver.Handlers {
	st, dataRoot := r.Store, r.DataRoot

	return mcpserver.Handlers{
		ListMaps:    handler.MapsListHandler(st),
		CreateMap:   handler.MapCreateHandler(st, r.mcpTokenScopes()),
		GetMap:      handler.GetMapHandler(st),
		UpdateMap:   handler.UpdateMapHandler(st, r.AddressServer != nil),
		DeleteMap:   handler.DeleteMapHandler(st, dataRoot),
		CopyMap:     handler.MapCopyHandler(st, dataRoot, r.ArchivePerms, r.mcpTokenScopes()),
		GetMapOwner: handler.MapOwnerGetHandler(st),
		SetMapOwner: handler.MapOwnerSetHandler(st),

		ListMapVersions:     handler.MapVersionsHandler(st),
		GetMapVersionBounds: handler.MapVersionBoundsHandler(st, dataRoot),
		DeleteMapVersion:    handler.AdminOnly(st, handler.MapVersionDeleteHandler(st, dataRoot)),

		ListMapAliases: handler.MapAliasesListHandler(st),
		GetMapAlias:    handler.MapAliasGetHandler(st),
		SetMapAlias:    handler.MapAliasSetHandler(st),
		DeleteMapAlias: handler.MapAliasDeleteHandler(st),

		ListLayers:    handler.MapLayersListHandler(st),
		GetLayer:      handler.MapLayerGetHandler(st),
		PutLayer:      handler.MapLayerPutHandler(st),
		SetLayerColor: handler.MapLayerColorPutHandler(st),
		DeleteLayer:   handler.MapLayerDeleteHandler(st),

		ListGeoObjects:  handler.GeoObjectsListHandler(st),
		CreateGeoObject: handler.GeoObjectCreateHandler(st),
		GetGeoObject:    handler.GeoObjectGetHandler(st),
		UpdateGeoObject: handler.GeoObjectUpdateHandler(st),
		DeleteGeoObject: handler.GeoObjectDeleteHandler(st),

		ListGeoObjectGroups:    handler.GeoObjectGroupsListHandler(st),
		PutGeoObjectGroup:      handler.GeoObjectGroupPutHandler(st),
		SetGeoObjectGroupColor: handler.GeoObjectGroupColorPutHandler(st),
		DeleteGeoObjectGroup:   handler.GeoObjectGroupDeleteHandler(st),
	}
}

// addressServerAvailable reports whether the address server can be used now:
// it is configured, or service discovery has found it.
func (r *routes) addressServerAvailable() bool {
	return r.AddressServer != nil && r.AddressServer.Configured()
}

// addressSearcher keeps a nil *addresssync.Client from becoming a non-nil
// interface.
func (r *routes) addressSearcher() handler.AddressSearcher {
	if r.AddressServer == nil {
		return nil
	}

	return r.AddressServer
}

// addressReverseGeocoder keeps a nil *addresssync.Client from becoming a
// non-nil interface.
func (r *routes) addressReverseGeocoder() handler.AddressReverseGeocoder {
	if r.AddressServer == nil {
		return nil
	}

	return r.AddressServer
}
