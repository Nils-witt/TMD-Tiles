package mcpserver

import (
	"context"
	"net/url"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// currentVersion is the version segment the REST API resolves to a map's
// current version, used when a tool's version argument is left out.
const currentVersion = "current"

// readOnly marks every tool as side-effect free and closed-world, which lets
// clients run them without asking the user for confirmation.
var readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: new(false)}

type mapArgs struct {
	MapID string `json:"mapId" jsonschema:"the map's UUID, as returned by list_maps"`
}

type versionArgs struct {
	MapID   string `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
}

type layerArgs struct {
	MapID   string `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Name    string `json:"name"              jsonschema:"the layer's name, as returned by list_layers"`
}

type geoObjectArgs struct {
	MapID    string `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version  string `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	ObjectID string `json:"objectId"          jsonschema:"the geo object's UUID, as returned by list_geo_objects"`
}

type listMapsArgs struct {
	Name             string `json:"name,omitempty"             jsonschema:"only maps whose name contains this text (case-insensitive)"`
	CreatedBy        string `json:"createdBy,omitempty"        jsonschema:"only maps created by this username"`
	VisibleToAll     *bool  `json:"visibleToAll,omitempty"     jsonschema:"only maps that are (true) or aren't (false) visible to every user"`
	AnonymousAllowed *bool  `json:"anonymousAllowed,omitempty" jsonschema:"only maps whose tiles can (true) or can't (false) be fetched anonymously"`
}

type listGeoObjectsArgs struct {
	MapID        string   `json:"mapId"                  jsonschema:"the map's UUID, as returned by list_maps"`
	Version      string   `json:"version,omitempty"      jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Name         string   `json:"name,omitempty"         jsonschema:"only objects whose name contains this text (case-insensitive)"`
	ExternalID   string   `json:"externalId,omitempty"   jsonschema:"only objects with this external id"`
	Street       string   `json:"street,omitempty"       jsonschema:"only objects on a street containing this text (case-insensitive)"`
	Postcode     string   `json:"postcode,omitempty"     jsonschema:"only objects with this postcode"`
	City         string   `json:"city,omitempty"         jsonschema:"only objects in a city containing this text (case-insensitive)"`
	CityDistrict string   `json:"cityDistrict,omitempty" jsonschema:"only objects in a city district containing this text (case-insensitive)"`
	CreatedBy    string   `json:"createdBy,omitempty"    jsonschema:"only objects created by this username"`
	MinLat       *float64 `json:"minLat,omitempty"       jsonschema:"bounding box south edge; minLat, maxLat, minLon and maxLon go together"`
	MaxLat       *float64 `json:"maxLat,omitempty"       jsonschema:"bounding box north edge"`
	MinLon       *float64 `json:"minLon,omitempty"       jsonschema:"bounding box west edge"`
	MaxLon       *float64 `json:"maxLon,omitempty"       jsonschema:"bounding box east edge"`
}

// Tool names, as agents call them. They are part of the MCP contract, so the
// tests refer to the same constants rather than repeating the strings.
const (
	toolListMaps            = "list_maps"
	toolGetMap              = "get_map"
	toolListMapVersions     = "list_map_versions"
	toolListMapAliases      = "list_map_aliases"
	toolGetMapVersionBounds = "get_map_version_bounds"
	toolListLayers          = "list_layers"
	toolGetLayer            = "get_layer"
	toolListGeoObjects      = "list_geo_objects"
	toolGetGeoObject        = "get_geo_object"
	toolListGeoObjectGroups = "list_geo_object_groups"
)

// addTools registers every tool on server. Each one only maps its arguments
// to a REST path and query (see apiClient.get).
func addTools(server *mcp.Server, api *apiClient) {
	addGetTool(server, api, &mcp.Tool{
		Name:        toolListMaps,
		Description: "Lists the maps the user can see, with their uuid, name, description and current version.",
	}, func(in listMapsArgs) (string, url.Values, error) {
		q := url.Values{}
		setString(q, "name", in.Name)
		setString(q, "createdBy", in.CreatedBy)
		setBool(q, "visibleToAll", in.VisibleToAll)
		setBool(q, "anonymousAllowed", in.AnonymousAllowed)

		return "/maps", q, nil
	})

	addGetTool(server, api, &mcp.Tool{
		Name:        toolGetMap,
		Description: "Gets one map.",
	}, func(in mapArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID)
		return p, nil, err
	})

	addGetTool(server, api, &mcp.Tool{
		Name:        toolListMapVersions,
		Description: "Lists a map's uploaded versions, most recent first. Users without access to every version only see the current one.",
	}, func(in mapArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID, "versions")
		return p, nil, err
	})

	addGetTool(server, api, &mcp.Tool{
		Name:        toolListMapAliases,
		Description: "Lists a map's version aliases: names such as \"stable\" that point at a version number.",
	}, func(in mapArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID, "aliases")
		return p, nil, err
	})

	addVersionTools(server, api)
}

// addVersionTools registers the tools about one map version's contents.
// Split out of addTools to keep its length in check.
func addVersionTools(server *mcp.Server, api *apiClient) {
	addGetTool(server, api, &mcp.Tool{
		Name:        toolGetMapVersionBounds,
		Description: "Gets the geographic extent (west/south/east/north, center and zoom range) of a map version's tiles.",
	}, func(in versionArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID, "version", versionOrCurrent(in.Version), "bounds")
		return p, nil, err
	})

	addGetTool(server, api, &mcp.Tool{
		Name:        toolListLayers,
		Description: "Lists a map version's GeoJSON layers (name and color, without their data).",
	}, func(in versionArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID, "version", versionOrCurrent(in.Version), "layers")
		return p, nil, err
	})

	addGetTool(server, api, &mcp.Tool{
		Name:        toolGetLayer,
		Description: "Gets a GeoJSON layer's document. Large layers are refused; there is no way to fetch part of one.",
	}, func(in layerArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID, "version", versionOrCurrent(in.Version), "layers", in.Name)
		return p, nil, err
	})

	addGetTool(server, api, &mcp.Tool{
		Name:        toolListGeoObjects,
		Description: "Lists a map version's geo objects (named points with an optional address and groups). All filters are optional and combine with AND.",
	}, func(in listGeoObjectsArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID, "version", versionOrCurrent(in.Version), "geo-objects")
		return p, geoObjectQuery(in), err
	})

	addGetTool(server, api, &mcp.Tool{
		Name:        toolGetGeoObject,
		Description: "Gets one geo object.",
	}, func(in geoObjectArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID, "version", versionOrCurrent(in.Version), "geo-objects", in.ObjectID)
		return p, nil, err
	})

	addGetTool(server, api, &mcp.Tool{
		Name:        toolListGeoObjectGroups,
		Description: "Lists the named groups (with their colors) a map version's geo objects can belong to.",
	}, func(in versionArgs) (string, url.Values, error) {
		p, err := apiPath("maps", in.MapID, "version", versionOrCurrent(in.Version), "geo-object-groups")
		return p, nil, err
	})
}

// addGetTool registers tool on server as a read-only tool that serves the
// REST GET request route builds from its arguments. An error from route
// (such as an empty id) becomes an error result the agent can correct.
func addGetTool[In any](server *mcp.Server, api *apiClient, tool *mcp.Tool, route func(In) (path string, query url.Values, err error)) {
	tool.Annotations = readOnly

	mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		path, query, err := route(in)
		if err != nil {
			return nil, nil, err
		}

		result, err := api.get(ctx, path, query)

		return result, nil, err
	})
}

// versionOrCurrent defaults an omitted version argument to the current one.
func versionOrCurrent(v string) string {
	if v == "" {
		return currentVersion
	}

	return v
}

// geoObjectQuery maps list_geo_objects' filters to the query parameters of
// GET /maps/{id}/version/{version}/geo-objects. The handler itself checks
// that the bounding box is given whole or not at all.
func geoObjectQuery(in listGeoObjectsArgs) url.Values {
	q := url.Values{}
	setString(q, "name", in.Name)
	setString(q, "externalId", in.ExternalID)
	setString(q, "street", in.Street)
	setString(q, "postcode", in.Postcode)
	setString(q, "city", in.City)
	setString(q, "cityDistrict", in.CityDistrict)
	setString(q, "createdBy", in.CreatedBy)
	setFloat(q, "minLat", in.MinLat)
	setFloat(q, "maxLat", in.MaxLat)
	setFloat(q, "minLon", in.MinLon)
	setFloat(q, "maxLon", in.MaxLon)

	return q
}

func setString(q url.Values, key, v string) {
	if v != "" {
		q.Set(key, v)
	}
}

func setBool(q url.Values, key string, v *bool) {
	if v != nil {
		q.Set(key, strconv.FormatBool(*v))
	}
}

func setFloat(q url.Values, key string, v *float64) {
	if v != nil {
		q.Set(key, strconv.FormatFloat(*v, 'f', -1, 64))
	}
}
