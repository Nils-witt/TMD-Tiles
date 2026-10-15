package mcpserver

import (
	"testing"
)

const (
	argVersion   = "version"
	argObjectID  = "objectId"
	argAlias     = "alias"
	argColor     = "color"
	argCity      = "city"
	argGroups    = "groups"
	argLatitude  = "latitude"
	argLongitude = "longitude"

	// Names of the alias, layer and group the calls address.
	testAlias = "stable"
	testLayer = "roads"
	testGroup = "public"
	testCity  = "Bonn"
)

// toolCalls is a call of every tool, at least once, with the request
// echoHandler sees for it: pattern|path|query|{name}|user|content type|body.
// TestToolGrants reuses each tool's first entry as a valid call.
var toolCalls = []struct {
	name string
	tool string
	args map[string]any
	want string
}{
	{
		name: "list maps without filters",
		tool: toolListMaps,
		args: map[string]any{},
		want: "GET /maps|/maps|||alice||",
	},
	{
		name: "list maps with filters",
		tool: toolListMaps,
		args: map[string]any{argName: "city plan", "visibleToAll": false},
		want: "GET /maps|/maps|name=city+plan&visibleToAll=false||alice||",
	},
	{
		name: "create map",
		tool: toolCreateMap,
		args: map[string]any{argName: "Plan", "visibleToAll": true},
		want: `POST /maps|/maps|||alice|application/json|{"name":"Plan","description":"","currentVersion":"","visibleToAll":true,"anonymousAllowed":false}`,
	},
	{
		name: "get map",
		tool: toolGetMap,
		args: map[string]any{argMapID: "m1"},
		want: "GET /maps/{id}|/maps/m1|||alice||",
	},
	{
		name: "update map",
		tool: toolUpdateMap,
		args: map[string]any{argMapID: "m1", argName: "Plan", "description": "d", "currentVersion": "2", "visibleToAll": false, "anonymousAllowed": true},
		want: `PUT /maps/{id}|/maps/m1|||alice|application/json|{"name":"Plan","description":"d","currentVersion":"2","visibleToAll":false,"anonymousAllowed":true}`,
	},
	{
		name: "delete map",
		tool: toolDeleteMap,
		args: map[string]any{argMapID: "m1"},
		want: "DELETE /maps/{id}|/maps/m1|||alice||",
	},
	{
		name: "copy map with the default name",
		tool: toolCopyMap,
		args: map[string]any{argMapID: "m1"},
		want: "POST /maps/{id}/copy|/maps/m1/copy|||alice|application/json|{}",
	},
	{
		name: "copy map with a name",
		tool: toolCopyMap,
		args: map[string]any{argMapID: "m1", argName: "B"},
		want: `POST /maps/{id}/copy|/maps/m1/copy|||alice|application/json|{"name":"B"}`,
	},
	{
		name: "get map owner",
		tool: toolGetMapOwner,
		args: map[string]any{argMapID: "m1"},
		want: "GET /maps/{id}/owner|/maps/m1/owner|||alice||",
	},
	{
		name: "set map owner",
		tool: toolSetMapOwner,
		args: map[string]any{argMapID: "m1", "owner": "bob"},
		want: `PUT /maps/{id}/owner|/maps/m1/owner|||alice|application/json|{"owner":"bob"}`,
	},
	{
		name: "list map versions",
		tool: toolListMapVersions,
		args: map[string]any{argMapID: "m1"},
		want: "GET /maps/{id}/versions|/maps/m1/versions|||alice||",
	},
	{
		name: "version defaults to current",
		tool: toolGetMapVersionBounds,
		args: map[string]any{argMapID: "m1"},
		want: "GET /maps/{id}/version/{version}/bounds|/maps/m1/version/current/bounds|||alice||",
	},
	{
		name: "delete map version",
		tool: toolDeleteMapVersion,
		args: map[string]any{argMapID: "m1", argVersion: "3"},
		want: "DELETE /maps/{id}/version/{version}|/maps/m1/version/3|||alice||",
	},
	{
		name: "list map aliases",
		tool: toolListMapAliases,
		args: map[string]any{argMapID: "m1"},
		want: "GET /maps/{id}/aliases|/maps/m1/aliases|||alice||",
	},
	{
		name: "get map alias",
		tool: toolGetMapAlias,
		args: map[string]any{argMapID: "m1", argAlias: testAlias},
		want: "GET /maps/{id}/aliases/{alias}|/maps/m1/aliases/stable|||alice||",
	},
	{
		name: "set map alias",
		tool: toolSetMapAlias,
		args: map[string]any{argMapID: "m1", argAlias: testAlias, argVersion: "3"},
		want: `PUT /maps/{id}/aliases/{alias}|/maps/m1/aliases/stable|||alice|application/json|{"version":"3"}`,
	},
	{
		name: "delete map alias",
		tool: toolDeleteMapAlias,
		args: map[string]any{argMapID: "m1", argAlias: testAlias},
		want: "DELETE /maps/{id}/aliases/{alias}|/maps/m1/aliases/stable|||alice||",
	},
	{
		name: "explicit version",
		tool: toolListLayers,
		args: map[string]any{argMapID: "m1", argVersion: "3"},
		want: "GET /maps/{id}/version/{version}/layers|/maps/m1/version/3/layers|||alice||",
	},
	{
		name: "layer name with a slash stays one segment",
		tool: toolGetLayer,
		args: map[string]any{argMapID: "m1", argVersion: testAlias, argName: "a/b?c"},
		want: "GET /maps/{id}/version/{version}/layers/{name}|/maps/m1/version/stable/layers/a%2Fb%3Fc||a/b?c|alice||",
	},
	{
		name: "put layer with a color",
		tool: toolPutLayer,
		args: map[string]any{argMapID: "m1", argName: testLayer, "geojson": map[string]any{"type": "FeatureCollection", "features": []any{}}, argColor: "#ff0000"},
		want: `PUT /maps/{id}/version/{version}/layers/{name}|/maps/m1/version/current/layers/roads|color=%23ff0000|roads|alice|application/geo+json|{"features":[],"type":"FeatureCollection"}`,
	},
	{
		name: "put layer keeping its color",
		tool: toolPutLayer,
		args: map[string]any{argMapID: "m1", argName: testLayer, "geojson": map[string]any{"type": "Point", "coordinates": []any{7.1, 50.7}}},
		want: `PUT /maps/{id}/version/{version}/layers/{name}|/maps/m1/version/current/layers/roads||roads|alice|application/geo+json|{"coordinates":[7.1,50.7],"type":"Point"}`,
	},
	{
		name: "set layer color",
		tool: toolSetLayerColor,
		args: map[string]any{argMapID: "m1", argName: testLayer, argColor: "#00ff00"},
		want: `PUT /maps/{id}/version/{version}/layers/{name}/color|/maps/m1/version/current/layers/roads/color||roads|alice|application/json|{"color":"#00ff00"}`,
	},
	{
		name: "remove layer color",
		tool: toolSetLayerColor,
		args: map[string]any{argMapID: "m1", argName: testLayer},
		want: `PUT /maps/{id}/version/{version}/layers/{name}/color|/maps/m1/version/current/layers/roads/color||roads|alice|application/json|{"color":null}`,
	},
	{
		name: "delete layer",
		tool: toolDeleteLayer,
		args: map[string]any{argMapID: "m1", argName: testLayer},
		want: "DELETE /maps/{id}/version/{version}/layers/{name}|/maps/m1/version/current/layers/roads||roads|alice||",
	},
	{
		name: "geo object filters and bounding box",
		tool: toolListGeoObjects,
		args: map[string]any{argMapID: "m1", argCity: testCity, "minLat": 50.5, "maxLat": 51, "minLon": 7, "maxLon": 7.25},
		want: "GET /maps/{id}/version/{version}/geo-objects|/maps/m1/version/current/geo-objects|city=Bonn&maxLat=51&maxLon=7.25&minLat=50.5&minLon=7||alice||",
	},
	{
		name: "create geo object",
		tool: toolCreateGeoObject,
		args: map[string]any{argMapID: "m1", argName: "Town hall", argLatitude: 50.7, argLongitude: 7.1, argCity: testCity, argGroups: []any{testGroup}},
		want: `POST /maps/{id}/version/{version}/geo-objects|/maps/m1/version/current/geo-objects|||alice|application/json|` +
			`{"name":"Town hall","externalId":"","latitude":50.7,"longitude":7.1,"street":"","housenumber":"","postcode":"","city":"Bonn","cityDistrict":"","groups":["public"]}`,
	},
	{
		name: "get geo object",
		tool: toolGetGeoObject,
		args: map[string]any{argMapID: "m1", argObjectID: "o1"},
		want: "GET /maps/{id}/version/{version}/geo-objects/{objectId}|/maps/m1/version/current/geo-objects/o1|||alice||",
	},
	{
		name: "update geo object",
		tool: toolUpdateGeoObject,
		args: map[string]any{
			argMapID: "m1", argVersion: "2", argObjectID: "o1", argName: "Town hall", argLatitude: 50.7, argLongitude: 7.1, "externalId": "x1",
			"street": "Markt", "housenumber": "2", "postcode": "53111", argCity: testCity, "cityDistrict": "Zentrum", argGroups: []any{},
		},
		want: `PUT /maps/{id}/version/{version}/geo-objects/{objectId}|/maps/m1/version/2/geo-objects/o1|||alice|application/json|` +
			`{"name":"Town hall","externalId":"x1","latitude":50.7,"longitude":7.1,"street":"Markt","housenumber":"2","postcode":"53111","city":"Bonn","cityDistrict":"Zentrum","groups":[]}`,
	},
	{
		name: "delete geo object",
		tool: toolDeleteGeoObject,
		args: map[string]any{argMapID: "m1", argObjectID: "o1"},
		want: "DELETE /maps/{id}/version/{version}/geo-objects/{objectId}|/maps/m1/version/current/geo-objects/o1|||alice||",
	},
	{
		name: "create geo objects",
		tool: toolCreateGeoObjects,
		args: map[string]any{argMapID: "m1", "objects": []any{
			map[string]any{argName: "A", argLatitude: 50.7, argLongitude: 7.1},
			map[string]any{argName: "B", argLatitude: 50.8, argLongitude: 7.2, argGroups: []any{testGroup}},
		}},
		want: `[{"index":0,"result":"POST /maps/{id}/version/{version}/geo-objects|/maps/m1/version/current/geo-objects|||alice|application/json|` +
			`{\"name\":\"A\",\"externalId\":\"\",\"latitude\":50.7,\"longitude\":7.1,\"street\":\"\",\"housenumber\":\"\",` +
			`\"postcode\":\"\",\"city\":\"\",\"cityDistrict\":\"\",\"groups\":null}"},` +
			`{"index":1,"result":"POST /maps/{id}/version/{version}/geo-objects|/maps/m1/version/current/geo-objects|||alice|application/json|` +
			`{\"name\":\"B\",\"externalId\":\"\",\"latitude\":50.8,\"longitude\":7.2,\"street\":\"\",\"housenumber\":\"\",` +
			`\"postcode\":\"\",\"city\":\"\",\"cityDistrict\":\"\",\"groups\":[\"public\"]}"}]`,
	},
	{
		name: "update geo objects",
		tool: toolUpdateGeoObjects,
		args: map[string]any{argMapID: "m1", argVersion: "2", "objects": []any{
			map[string]any{
				argObjectID: "o1", argName: "A", argLatitude: 50.7, argLongitude: 7.1, "externalId": "x1",
				"street": "Markt", "housenumber": "2", "postcode": "53111", argCity: testCity, "cityDistrict": "Zentrum", argGroups: []any{},
			},
		}},
		want: `[{"index":0,"result":"PUT /maps/{id}/version/{version}/geo-objects/{objectId}|/maps/m1/version/2/geo-objects/o1|||alice|application/json|` +
			`{\"name\":\"A\",\"externalId\":\"x1\",\"latitude\":50.7,\"longitude\":7.1,\"street\":\"Markt\",\"housenumber\":\"2\",` +
			`\"postcode\":\"53111\",\"city\":\"Bonn\",\"cityDistrict\":\"Zentrum\",\"groups\":[]}"}]`,
	},
	{
		name: "list geo object groups",
		tool: toolListGeoObjectGroups,
		args: map[string]any{argMapID: "m1"},
		want: "GET /maps/{id}/version/{version}/geo-object-groups|/maps/m1/version/current/geo-object-groups|||alice||",
	},
	{
		name: "put geo object group with a color",
		tool: toolPutGeoObjectGroup,
		args: map[string]any{argMapID: "m1", argName: testGroup, argColor: "#0000ff"},
		want: "PUT /maps/{id}/version/{version}/geo-object-groups/{name}|/maps/m1/version/current/geo-object-groups/public|color=%230000ff|public|alice||",
	},
	{
		name: "remove geo object group color",
		tool: toolSetGeoObjectGroupColor,
		args: map[string]any{argMapID: "m1", argName: testGroup},
		want: `PUT /maps/{id}/version/{version}/geo-object-groups/{name}/color|/maps/m1/version/current/geo-object-groups/public/color||public|alice|application/json|{"color":null}`,
	},
	{
		name: "delete geo object group",
		tool: toolDeleteGeoObjectGroup,
		args: map[string]any{argMapID: "m1", argName: testGroup},
		want: "DELETE /maps/{id}/version/{version}/geo-object-groups/{name}|/maps/m1/version/current/geo-object-groups/public||public|alice||",
	},
}

// sampleArgs returns the arguments of tool's first entry in toolCalls.
func sampleArgs(t *testing.T, tool string) map[string]any {
	t.Helper()

	for _, c := range toolCalls {
		if c.tool == tool {
			return c.args
		}
	}

	t.Fatalf("no call of %s in toolCalls", tool)

	return nil
}

func TestToolsRouteToRESTHandlers(t *testing.T) {
	t.Parallel()

	session := connect(t, echoHandlers(), fullAccess)

	for _, tt := range toolCalls {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := callTool(t, session, tt.tool, tt.args)
			if res.IsError {
				t.Fatalf("call %s: error result %q", tt.tool, resultText(t, res))
			}

			if got := resultText(t, res); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}
