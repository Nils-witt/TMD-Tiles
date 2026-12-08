package mcpserver

import (
	"strings"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// As the store hands grants out (see domain.MCPAccess), write and delete
// come with read.
var (
	readOnlyAccess = domain.MCPAccess{Read: true}
	writeAccess    = domain.MCPAccess{Read: true, Write: true}
	deleteAccess   = domain.MCPAccess{Read: true, Delete: true}
)

func fullAccessWithout(revoke func(*domain.MCPGrants)) domain.MCPGrants {
	g := fullAccess
	revoke(&g)

	return g
}

func TestToolGrants(t *testing.T) {
	t.Parallel()

	noMapsRead := func(g *domain.MCPGrants) { g.Maps = domain.MCPAccess{} }
	noMapsWrite := func(g *domain.MCPGrants) { g.Maps = deleteAccess }
	noMapsDelete := func(g *domain.MCPGrants) { g.Maps = writeAccess }
	noLayersRead := func(g *domain.MCPGrants) { g.Layers = domain.MCPAccess{} }
	noLayersWrite := func(g *domain.MCPGrants) { g.Layers = deleteAccess }
	noLayersDelete := func(g *domain.MCPGrants) { g.Layers = writeAccess }
	noGeoRead := func(g *domain.MCPGrants) { g.GeoObjects = domain.MCPAccess{} }
	noGeoWrite := func(g *domain.MCPGrants) { g.GeoObjects = deleteAccess }
	noGeoDelete := func(g *domain.MCPGrants) { g.GeoObjects = writeAccess }
	noCreate := func(g *domain.MCPGrants) { g.CreateMaps = false }

	tests := []struct {
		tool    string
		enough  domain.MCPGrants
		revoke  func(*domain.MCPGrants)
		missing requirement
	}{
		{toolListMaps, domain.MCPGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolCreateMap, domain.MCPGrants{CreateMaps: true}, noCreate, needCreateMaps},
		{toolGetMap, domain.MCPGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolUpdateMap, domain.MCPGrants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolDeleteMap, domain.MCPGrants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolCopyMap, domain.MCPGrants{Maps: readOnlyAccess, CreateMaps: true}, noCreate, needCreateMaps},
		{toolCopyMap, domain.MCPGrants{Maps: readOnlyAccess, CreateMaps: true}, noMapsRead, needMapsRead},
		{toolGetMapOwner, domain.MCPGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolSetMapOwner, domain.MCPGrants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolListMapVersions, domain.MCPGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolGetMapVersionBounds, domain.MCPGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolDeleteMapVersion, domain.MCPGrants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolListMapAliases, domain.MCPGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolGetMapAlias, domain.MCPGrants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolSetMapAlias, domain.MCPGrants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolDeleteMapAlias, domain.MCPGrants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolListLayers, domain.MCPGrants{Layers: readOnlyAccess}, noLayersRead, needLayersRead},
		{toolGetLayer, domain.MCPGrants{Layers: readOnlyAccess}, noLayersRead, needLayersRead},
		{toolPutLayer, domain.MCPGrants{Layers: writeAccess}, noLayersWrite, needLayersWrite},
		{toolSetLayerColor, domain.MCPGrants{Layers: writeAccess}, noLayersWrite, needLayersWrite},
		{toolDeleteLayer, domain.MCPGrants{Layers: deleteAccess}, noLayersDelete, needLayersDelete},
		{toolListGeoObjects, domain.MCPGrants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolCreateGeoObject, domain.MCPGrants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolGetGeoObject, domain.MCPGrants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolUpdateGeoObject, domain.MCPGrants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolDeleteGeoObject, domain.MCPGrants{GeoObjects: deleteAccess}, noGeoDelete, needGeoObjectsDelete},
		{toolListGeoObjectGroups, domain.MCPGrants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolPutGeoObjectGroup, domain.MCPGrants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolSetGeoObjectGroupColor, domain.MCPGrants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolDeleteGeoObjectGroup, domain.MCPGrants{GeoObjects: deleteAccess}, noGeoDelete, needGeoObjectsDelete},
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
	session := connect(t, echoHandlers(), domain.MCPGrants{})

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
