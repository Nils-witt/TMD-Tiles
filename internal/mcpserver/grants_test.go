package mcpserver

import (
	"strings"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/kittokens"
)

// As the store hands grants out (see kittokens.Access), write and delete
// come with read.
var (
	readOnlyAccess = kittokens.Access{Read: true}
	writeAccess    = kittokens.Access{Read: true, Write: true}
	deleteAccess   = kittokens.Access{Read: true, Delete: true}
)

func fullAccessWithout(revoke func(*kittokens.Grants)) kittokens.Grants {
	g := fullAccess
	revoke(&g)

	return g
}

func TestToolGrants(t *testing.T) {
	t.Parallel()

	noMapsRead := func(g *kittokens.Grants) { g.Maps = kittokens.Access{} }
	noMapsWrite := func(g *kittokens.Grants) { g.Maps = deleteAccess }
	noMapsDelete := func(g *kittokens.Grants) { g.Maps = writeAccess }
	noLayersRead := func(g *kittokens.Grants) { g.Layers = kittokens.Access{} }
	noLayersWrite := func(g *kittokens.Grants) { g.Layers = deleteAccess }
	noLayersDelete := func(g *kittokens.Grants) { g.Layers = writeAccess }
	noGeoRead := func(g *kittokens.Grants) { g.GeoObjects = kittokens.Access{} }
	noGeoWrite := func(g *kittokens.Grants) { g.GeoObjects = deleteAccess }
	noGeoDelete := func(g *kittokens.Grants) { g.GeoObjects = writeAccess }
	noCreate := func(g *kittokens.Grants) { g.CreateMaps = false }

	tests := []struct {
		tool    string
		enough  kittokens.Grants
		revoke  func(*kittokens.Grants)
		missing requirement
	}{
		{toolListMaps, kittokens.Grants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolCreateMap, kittokens.Grants{CreateMaps: true}, noCreate, needCreateMaps},
		{toolGetMap, kittokens.Grants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolUpdateMap, kittokens.Grants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolDeleteMap, kittokens.Grants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolCopyMap, kittokens.Grants{Maps: readOnlyAccess, CreateMaps: true}, noCreate, needCreateMaps},
		{toolCopyMap, kittokens.Grants{Maps: readOnlyAccess, CreateMaps: true}, noMapsRead, needMapsRead},
		{toolGetMapOwner, kittokens.Grants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolSetMapOwner, kittokens.Grants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolListMapVersions, kittokens.Grants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolGetMapVersionBounds, kittokens.Grants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolDeleteMapVersion, kittokens.Grants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolListMapAliases, kittokens.Grants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolGetMapAlias, kittokens.Grants{Maps: readOnlyAccess}, noMapsRead, needMapsRead},
		{toolSetMapAlias, kittokens.Grants{Maps: writeAccess}, noMapsWrite, needMapsWrite},
		{toolDeleteMapAlias, kittokens.Grants{Maps: deleteAccess}, noMapsDelete, needMapsDelete},
		{toolListLayers, kittokens.Grants{Layers: readOnlyAccess}, noLayersRead, needLayersRead},
		{toolGetLayer, kittokens.Grants{Layers: readOnlyAccess}, noLayersRead, needLayersRead},
		{toolPutLayer, kittokens.Grants{Layers: writeAccess}, noLayersWrite, needLayersWrite},
		{toolSetLayerColor, kittokens.Grants{Layers: writeAccess}, noLayersWrite, needLayersWrite},
		{toolDeleteLayer, kittokens.Grants{Layers: deleteAccess}, noLayersDelete, needLayersDelete},
		{toolListGeoObjects, kittokens.Grants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolCreateGeoObject, kittokens.Grants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolGetGeoObject, kittokens.Grants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolUpdateGeoObject, kittokens.Grants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolDeleteGeoObject, kittokens.Grants{GeoObjects: deleteAccess}, noGeoDelete, needGeoObjectsDelete},
		{toolListGeoObjectGroups, kittokens.Grants{GeoObjects: readOnlyAccess}, noGeoRead, needGeoObjectsRead},
		{toolPutGeoObjectGroup, kittokens.Grants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolSetGeoObjectGroupColor, kittokens.Grants{GeoObjects: writeAccess}, noGeoWrite, needGeoObjectsWrite},
		{toolDeleteGeoObjectGroup, kittokens.Grants{GeoObjects: deleteAccess}, noGeoDelete, needGeoObjectsDelete},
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
	session := connect(t, echoHandlers(), kittokens.Grants{})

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
