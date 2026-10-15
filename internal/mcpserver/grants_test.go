package mcpserver

import (
	"strings"
	"testing"

	"nilswitt.dev/tileserve-go/internal/store"
)

// Grants as the store hands them out (see store.MCPTokenAccess): write and
// delete come with read.
var (
	readOnlyAccess = store.MCPTokenAccess{Read: true}
	writeAccess    = store.MCPTokenAccess{Read: true, Write: true}
	deleteAccess   = store.MCPTokenAccess{Read: true, Delete: true}
)

// fullAccessWithout returns fullAccess changed by revoke.
func fullAccessWithout(revoke func(*store.MCPTokenGrants)) store.MCPTokenGrants {
	g := fullAccess
	revoke(&g)

	return g
}

func TestToolGrants(t *testing.T) {
	t.Parallel()

	noMapsRead := func(g *store.MCPTokenGrants) { g.Maps = store.MCPTokenAccess{} }
	noMapsWrite := func(g *store.MCPTokenGrants) { g.Maps = deleteAccess }
	noMapsDelete := func(g *store.MCPTokenGrants) { g.Maps = writeAccess }
	noLayersRead := func(g *store.MCPTokenGrants) { g.Layers = store.MCPTokenAccess{} }
	noLayersWrite := func(g *store.MCPTokenGrants) { g.Layers = deleteAccess }
	noLayersDelete := func(g *store.MCPTokenGrants) { g.Layers = writeAccess }
	noGeoRead := func(g *store.MCPTokenGrants) { g.GeoObjects = store.MCPTokenAccess{} }
	noGeoWrite := func(g *store.MCPTokenGrants) { g.GeoObjects = deleteAccess }
	noGeoDelete := func(g *store.MCPTokenGrants) { g.GeoObjects = writeAccess }
	noCreate := func(g *store.MCPTokenGrants) { g.CreateMaps = false }

	tests := []struct {
		tool string
		// enough is the least a token needs for the call.
		enough store.MCPTokenGrants
		// revoke takes the needed grant away from a full-access token,
		// leaving the error to name missing.
		revoke  func(*store.MCPTokenGrants)
		missing requirement
	}{
		{toolListMaps, store.MCPTokenGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolCreateMap, store.MCPTokenGrants{CreateMaps: true}, noCreate, needCreateMaps},
		{toolGetMap, store.MCPTokenGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolUpdateMap, store.MCPTokenGrants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolDeleteMap, store.MCPTokenGrants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolCopyMap, store.MCPTokenGrants{Maps: readOnlyAccess, CreateMaps: true}, noCreate, needCreateMaps},
		{toolCopyMap, store.MCPTokenGrants{Maps: readOnlyAccess, CreateMaps: true}, noMapsRead, needMapsRead},
		{toolGetMapOwner, store.MCPTokenGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolSetMapOwner, store.MCPTokenGrants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolListMapVersions, store.MCPTokenGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolGetMapVersionBounds, store.MCPTokenGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolDeleteMapVersion, store.MCPTokenGrants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolListMapAliases, store.MCPTokenGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolGetMapAlias, store.MCPTokenGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolSetMapAlias, store.MCPTokenGrants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolDeleteMapAlias, store.MCPTokenGrants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolListLayers, store.MCPTokenGrants{Layers: readOnlyAccess}, noLayersRead, needLayersRead},
		{toolGetLayer, store.MCPTokenGrants{Layers: readOnlyAccess}, noLayersRead, needLayersRead},
		{toolPutLayer, store.MCPTokenGrants{Layers: writeAccess}, noLayersWrite, needLayersWrite},
		{toolSetLayerColor, store.MCPTokenGrants{Layers: writeAccess}, noLayersWrite, needLayersWrite},
		{toolDeleteLayer, store.MCPTokenGrants{Layers: deleteAccess}, noLayersDelete, needLayersDelete},
		{toolListGeoObjects, store.MCPTokenGrants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolCreateGeoObject, store.MCPTokenGrants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolGetGeoObject, store.MCPTokenGrants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolUpdateGeoObject, store.MCPTokenGrants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolDeleteGeoObject, store.MCPTokenGrants{GeoObjects: deleteAccess}, noGeoDelete, needGeoObjectsDelete},
		{toolListGeoObjectGroups, store.MCPTokenGrants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolPutGeoObjectGroup, store.MCPTokenGrants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolSetGeoObjectGroupColor, store.MCPTokenGrants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolDeleteGeoObjectGroup, store.MCPTokenGrants{GeoObjects: deleteAccess}, noGeoDelete, needGeoObjectsDelete},
	}

	for _, tt := range tests {
		t.Run(tt.tool+" without "+tt.missing.name, func(t *testing.T) {
			t.Parallel()

			args := sampleArgs(t, tt.tool)

			if res := callTool(t, connect(t, echoHandlers(), tt.enough), tt.tool, args); res.IsError {
				t.Errorf("with %+v: got error result %q, want success", tt.enough, resultText(t, res))
			}

			res := callTool(t, connect(t, echoHandlers(), fullAccessWithout(tt.revoke)), tt.tool, args)
			if !res.IsError || !strings.Contains(resultText(t, res), "lacks "+tt.missing.name+";") {
				t.Errorf("without %s: got %+v, want an error result naming it", tt.missing.name, res.Content)
			}
		})
	}
}

func TestToolGrantsCoverEveryTool(t *testing.T) {
	t.Parallel()

	res, err := connect(t, echoHandlers(), fullAccess).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}

	// Every tool needs at least one grant: a token without any can't call
	// a single one.
	session := connect(t, echoHandlers(), store.MCPTokenGrants{})

	for _, tool := range res.Tools {
		t.Run(tool.Name, func(t *testing.T) {
			t.Parallel()

			res := callTool(t, session, tool.Name, sampleArgs(t, tool.Name))
			if !res.IsError || !strings.Contains(resultText(t, res), "this MCP token lacks ") {
				t.Errorf("got %+v, want an error result naming a missing grant", res.Content)
			}
		})
	}
}
