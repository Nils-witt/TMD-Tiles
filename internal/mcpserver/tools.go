package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// currentVersion is the version segment the REST API resolves to a map's
// current version, used when a tool's version argument is left out.
const currentVersion = "current"

// Path segments of the per-map and per-version sub-resources.
const (
	segAliases         = "aliases"
	segColor           = "color"
	segLayers          = "layers"
	segGeoObjects      = "geo-objects"
	segGeoObjectGroups = "geo-object-groups"
)

// Content types of request bodies.
const (
	contentTypeJSON    = "application/json"
	contentTypeGeoJSON = "application/geo+json"
)

// Annotations of the three kinds of tools. None reaches beyond this server,
// so all are closed-world.
var (
	// readOnly tools have no side effects, which lets clients run them
	// without asking the user for confirmation.
	readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: new(false)}
	// additive tools create something new on every call.
	additive = &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}
	// destructive tools replace or delete what is there; repeating a call
	// changes nothing more.
	destructive = &mcp.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: new(false)}
)

type mapArgs struct {
	MapID string `json:"mapId" jsonschema:"the map's UUID, as returned by list_maps"`
}

type versionArgs struct {
	MapID   string `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
}

type namedArgs struct {
	MapID   string `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Name    string `json:"name"              jsonschema:"the name, as returned by the matching list tool"`
}

type colorArgs struct {
	MapID   string  `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string  `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Name    string  `json:"name"              jsonschema:"the name, as returned by the matching list tool"`
	Color   *string `json:"color,omitempty"   jsonschema:"a \"#rrggbb\" color; leave it out to remove the color"`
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

type createMapArgs struct {
	Name             string `json:"name"                       jsonschema:"the new map's name"`
	Description      string `json:"description,omitempty"      jsonschema:"a description of at most 4000 characters"`
	VisibleToAll     bool   `json:"visibleToAll,omitempty"     jsonschema:"whether every user can see the map (default false)"`
	AnonymousAllowed bool   `json:"anonymousAllowed,omitempty" jsonschema:"whether the map's tiles can be fetched without signing in (default false)"`
}

type updateMapArgs struct {
	MapID            string `json:"mapId"            jsonschema:"the map's UUID, as returned by list_maps"`
	Name             string `json:"name"             jsonschema:"the map's name"`
	Description      string `json:"description"      jsonschema:"a description of at most 4000 characters, or empty"`
	CurrentVersion   string `json:"currentVersion"   jsonschema:"the version number served as \"current\", as returned by list_map_versions"`
	VisibleToAll     bool   `json:"visibleToAll"     jsonschema:"whether every user can see the map"`
	AnonymousAllowed bool   `json:"anonymousAllowed" jsonschema:"whether the map's tiles can be fetched without signing in"`
}

// mapBody is the body of POST /maps and PUT /maps/{id}.
type mapBody struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	CurrentVersion   string `json:"currentVersion"`
	VisibleToAll     bool   `json:"visibleToAll"`
	AnonymousAllowed bool   `json:"anonymousAllowed"`
}

type copyMapArgs struct {
	MapID string `json:"mapId"          jsonschema:"the UUID of the map to copy, as returned by list_maps"`
	Name  string `json:"name,omitempty" jsonschema:"the copy's name (default: the original's name plus \" (copy)\")"`
}

type setMapOwnerArgs struct {
	MapID string `json:"mapId" jsonschema:"the map's UUID, as returned by list_maps"`
	Owner string `json:"owner" jsonschema:"the username of the new owner"`
}

type deleteMapVersionArgs struct {
	MapID   string `json:"mapId"   jsonschema:"the map's UUID, as returned by list_maps"`
	Version string `json:"version" jsonschema:"the version number to delete; an alias or \"current\" is not accepted"`
}

type aliasArgs struct {
	MapID string `json:"mapId" jsonschema:"the map's UUID, as returned by list_maps"`
	Alias string `json:"alias" jsonschema:"the alias name, as returned by list_map_aliases"`
}

type setMapAliasArgs struct {
	MapID   string `json:"mapId"   jsonschema:"the map's UUID, as returned by list_maps"`
	Alias   string `json:"alias"   jsonschema:"the alias name; not purely numeric and not \"current\""`
	Version string `json:"version" jsonschema:"the version number the alias points at"`
}

type putLayerArgs struct {
	MapID   string         `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string         `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Name    string         `json:"name"              jsonschema:"the layer's name"`
	GeoJSON map[string]any `json:"geojson"           jsonschema:"the GeoJSON document: a FeatureCollection, a Feature or a geometry"`
	Color   string         `json:"color,omitempty"   jsonschema:"a \"#rrggbb\" color; left out, a replaced layer keeps its color"`
}

type putGeoObjectGroupArgs struct {
	MapID   string `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Name    string `json:"name"              jsonschema:"the group's name"`
	Color   string `json:"color,omitempty"   jsonschema:"a \"#rrggbb\" color; left out, an existing group keeps its color"`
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

type createGeoObjectArgs struct {
	MapID        string   `json:"mapId"                  jsonschema:"the map's UUID, as returned by list_maps"`
	Version      string   `json:"version,omitempty"      jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Name         string   `json:"name"                   jsonschema:"the object's name"`
	Latitude     float64  `json:"latitude"               jsonschema:"latitude in degrees (WGS 84)"`
	Longitude    float64  `json:"longitude"              jsonschema:"longitude in degrees (WGS 84)"`
	ExternalID   string   `json:"externalId,omitempty"   jsonschema:"an id from another system"`
	Street       string   `json:"street,omitempty"       jsonschema:"street name"`
	HouseNumber  string   `json:"housenumber,omitempty"  jsonschema:"house number"`
	Postcode     string   `json:"postcode,omitempty"     jsonschema:"postcode"`
	City         string   `json:"city,omitempty"         jsonschema:"city"`
	CityDistrict string   `json:"cityDistrict,omitempty" jsonschema:"city district"`
	Groups       []string `json:"groups,omitempty"       jsonschema:"names of existing geo object groups (see list_geo_object_groups) the object belongs to"`
}

type updateGeoObjectArgs struct {
	MapID        string   `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version      string   `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	ObjectID     string   `json:"objectId"          jsonschema:"the geo object's UUID, as returned by list_geo_objects"`
	Name         string   `json:"name"              jsonschema:"the object's name"`
	Latitude     float64  `json:"latitude"          jsonschema:"latitude in degrees (WGS 84)"`
	Longitude    float64  `json:"longitude"         jsonschema:"longitude in degrees (WGS 84)"`
	ExternalID   string   `json:"externalId"        jsonschema:"an id from another system, or empty"`
	Street       string   `json:"street"            jsonschema:"street name, or empty"`
	HouseNumber  string   `json:"housenumber"       jsonschema:"house number, or empty"`
	Postcode     string   `json:"postcode"          jsonschema:"postcode, or empty"`
	City         string   `json:"city"              jsonschema:"city, or empty"`
	CityDistrict string   `json:"cityDistrict"      jsonschema:"city district, or empty"`
	Groups       []string `json:"groups"            jsonschema:"names of existing geo object groups (see list_geo_object_groups) the object belongs to, or empty"`
}

// geoObjectBody is the body of POST .../geo-objects and PUT
// .../geo-objects/{objectId}.
type geoObjectBody struct {
	Name         string   `json:"name"`
	ExternalID   string   `json:"externalId"`
	Latitude     float64  `json:"latitude"`
	Longitude    float64  `json:"longitude"`
	Street       string   `json:"street"`
	HouseNumber  string   `json:"housenumber"`
	Postcode     string   `json:"postcode"`
	City         string   `json:"city"`
	CityDistrict string   `json:"cityDistrict"`
	Groups       []string `json:"groups"`
}

// Tool names, as agents call them. They are part of the MCP contract, so the
// tests refer to the same constants rather than repeating the strings.
const (
	toolListMaps            = "list_maps"
	toolCreateMap           = "create_map"
	toolGetMap              = "get_map"
	toolUpdateMap           = "update_map"
	toolDeleteMap           = "delete_map"
	toolCopyMap             = "copy_map"
	toolGetMapOwner         = "get_map_owner"
	toolSetMapOwner         = "set_map_owner"
	toolListMapVersions     = "list_map_versions"
	toolGetMapVersionBounds = "get_map_version_bounds"
	toolDeleteMapVersion    = "delete_map_version"
	toolListMapAliases      = "list_map_aliases"
	toolGetMapAlias         = "get_map_alias"
	toolSetMapAlias         = "set_map_alias"
	toolDeleteMapAlias      = "delete_map_alias"

	toolListLayers    = "list_layers"
	toolGetLayer      = "get_layer"
	toolPutLayer      = "put_layer"
	toolSetLayerColor = "set_layer_color"
	toolDeleteLayer   = "delete_layer"

	toolListGeoObjects         = "list_geo_objects"
	toolCreateGeoObject        = "create_geo_object"
	toolGetGeoObject           = "get_geo_object"
	toolUpdateGeoObject        = "update_geo_object"
	toolDeleteGeoObject        = "delete_geo_object"
	toolCreateGeoObjects       = "create_geo_objects"
	toolUpdateGeoObjects       = "update_geo_objects"
	toolListGeoObjectGroups    = "list_geo_object_groups"
	toolPutGeoObjectGroup      = "put_geo_object_group"
	toolSetGeoObjectGroupColor = "set_geo_object_group_color"
	toolDeleteGeoObjectGroup   = "delete_geo_object_group"
)

// addTools registers every tool on server. Each one only checks the calling
// token's grants and maps its arguments to a REST request (see
// addAPITool); the REST handler does the rest.
func addTools(server *mcp.Server, api *apiClient) {
	addMapTools(server, api)
	addMapVersionTools(server, api)
	addMapAliasTools(server, api)
	addLayerTools(server, api)
	addGeoObjectTools(server, api)
	addBulkGeoObjectTools(server, api)
	addGeoObjectGroupTools(server, api)
}

// addMapTools registers the tools about maps themselves.
func addMapTools(server *mcp.Server, api *apiClient) {
	addAPITool(server, api, &mcp.Tool{
		Name:        toolListMaps,
		Description: "Lists the maps the token can reach, with their uuid, name, description and current version.",
		Annotations: readOnly,
	}, []requirement{needMapsRead}, func(in listMapsArgs) (apiRequest, error) {
		q := url.Values{}
		setString(q, "name", in.Name)
		setString(q, "createdBy", in.CreatedBy)
		setBool(q, "visibleToAll", in.VisibleToAll)
		setBool(q, "anonymousAllowed", in.AnonymousAllowed)

		return queryRequest(q, "maps")
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolCreateMap,
		Description: "Creates a new, empty map owned by the user, and returns it. Versions are uploaded outside MCP.",
		Annotations: additive,
	}, []requirement{needCreateMaps}, func(in createMapArgs) (apiRequest, error) {
		return jsonRequest(http.MethodPost, mapBody{
			Name:             in.Name,
			Description:      in.Description,
			VisibleToAll:     in.VisibleToAll,
			AnonymousAllowed: in.AnonymousAllowed,
		}, "maps")
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolGetMap,
		Description: "Gets one map.",
		Annotations: readOnly,
	}, []requirement{needMapsRead}, func(in mapArgs) (apiRequest, error) {
		return request(http.MethodGet, mapSegments(in.MapID)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name: toolUpdateMap,
		Description: "Replaces a map's name, description, current version and visibility flags, and returns the map. " +
			"Every field is replaced, so pass the current values (see get_map) of those to keep. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needMapsWrite}, func(in updateMapArgs) (apiRequest, error) {
		return jsonRequest(http.MethodPut, mapBody{
			Name:             in.Name,
			Description:      in.Description,
			CurrentVersion:   in.CurrentVersion,
			VisibleToAll:     in.VisibleToAll,
			AnonymousAllowed: in.AnonymousAllowed,
		}, mapSegments(in.MapID)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolDeleteMap,
		Description: "Deletes a map with all its versions, layers and geo objects. Synced maps can't be deleted.",
		Annotations: destructive,
	}, []requirement{needMapsDelete}, func(in mapArgs) (apiRequest, error) {
		return request(http.MethodDelete, mapSegments(in.MapID)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name: toolCopyMap,
		Description: "Copies a map, with every version the user can see, into a new map owned by the user, and returns the copy. " +
			"Its permission grants come along only if the user may manage the original's.",
		Annotations: additive,
	}, []requirement{needCreateMaps, needMapsRead}, func(in copyMapArgs) (apiRequest, error) {
		return jsonRequest(http.MethodPost, struct {
			Name string `json:"name,omitempty"`
		}{in.Name}, mapSegments(in.MapID, "copy")...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolGetMapOwner,
		Description: "Gets a map's owner.",
		Annotations: readOnly,
	}, []requirement{needMapsRead}, func(in mapArgs) (apiRequest, error) {
		return request(http.MethodGet, mapSegments(in.MapID, "owner")...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolSetMapOwner,
		Description: "Transfers a map to another user. Only an admin or the map's current owner may do this.",
		Annotations: destructive,
	}, []requirement{needMapsWrite}, func(in setMapOwnerArgs) (apiRequest, error) {
		return jsonRequest(http.MethodPut, struct {
			Owner string `json:"owner"`
		}{in.Owner}, mapSegments(in.MapID, "owner")...)
	})
}

// addMapVersionTools registers the tools about a map's uploaded versions.
func addMapVersionTools(server *mcp.Server, api *apiClient) {
	addAPITool(server, api, &mcp.Tool{
		Name:        toolListMapVersions,
		Description: "Lists a map's uploaded versions, most recent first. Users without access to every version only see the current one.",
		Annotations: readOnly,
	}, []requirement{needMapsRead}, func(in mapArgs) (apiRequest, error) {
		return request(http.MethodGet, mapSegments(in.MapID, "versions")...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolGetMapVersionBounds,
		Description: "Gets the geographic extent (west/south/east/north, center and zoom range) of a map version's tiles.",
		Annotations: readOnly,
	}, []requirement{needMapsRead}, func(in versionArgs) (apiRequest, error) {
		return request(http.MethodGet, versionSegments(in.MapID, in.Version, "bounds")...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name: toolDeleteMapVersion,
		Description: "Deletes one version of a map, with its tiles, layers, geo objects and aliases. Admins only. " +
			"The map's current version and versions of synced maps can't be deleted.",
		Annotations: destructive,
	}, []requirement{needMapsDelete}, func(in deleteMapVersionArgs) (apiRequest, error) {
		return request(http.MethodDelete, mapSegments(in.MapID, "version", in.Version)...)
	})
}

// addMapAliasTools registers the tools about a map's version aliases.
func addMapAliasTools(server *mcp.Server, api *apiClient) {
	addAPITool(server, api, &mcp.Tool{
		Name:        toolListMapAliases,
		Description: "Lists a map's version aliases: names such as \"stable\" that point at a version number.",
		Annotations: readOnly,
	}, []requirement{needMapsRead}, func(in mapArgs) (apiRequest, error) {
		return request(http.MethodGet, mapSegments(in.MapID, segAliases)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolGetMapAlias,
		Description: "Gets the version number one of a map's aliases points at.",
		Annotations: readOnly,
	}, []requirement{needMapsRead}, func(in aliasArgs) (apiRequest, error) {
		return request(http.MethodGet, mapSegments(in.MapID, segAliases, in.Alias)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolSetMapAlias,
		Description: "Creates or moves a map's version alias, pointing it at a version number. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needMapsWrite}, func(in setMapAliasArgs) (apiRequest, error) {
		return jsonRequest(http.MethodPut, struct {
			Version string `json:"version"`
		}{in.Version}, mapSegments(in.MapID, segAliases, in.Alias)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolDeleteMapAlias,
		Description: "Deletes a map's version alias; the version itself stays. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needMapsDelete}, func(in aliasArgs) (apiRequest, error) {
		return request(http.MethodDelete, mapSegments(in.MapID, segAliases, in.Alias)...)
	})
}

// addLayerTools registers the tools about a map version's GeoJSON layers.
func addLayerTools(server *mcp.Server, api *apiClient) {
	addAPITool(server, api, &mcp.Tool{
		Name:        toolListLayers,
		Description: "Lists a map version's GeoJSON layers (name and color, without their data).",
		Annotations: readOnly,
	}, []requirement{needLayersRead}, func(in versionArgs) (apiRequest, error) {
		return request(http.MethodGet, versionSegments(in.MapID, in.Version, segLayers)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolGetLayer,
		Description: "Gets a GeoJSON layer's document. Large layers are refused; there is no way to fetch part of one.",
		Annotations: readOnly,
	}, []requirement{needLayersRead}, func(in namedArgs) (apiRequest, error) {
		return request(http.MethodGet, versionSegments(in.MapID, in.Version, segLayers, in.Name)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolPutLayer,
		Description: "Creates or replaces a GeoJSON layer of a map version, and returns its name and color. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needLayersWrite}, func(in putLayerArgs) (apiRequest, error) {
		req, err := jsonRequest(http.MethodPut, in.GeoJSON, versionSegments(in.MapID, in.Version, segLayers, in.Name)...)
		req.contentType = contentTypeGeoJSON
		req.query = url.Values{}
		setString(req.query, segColor, in.Color)

		return req, err
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolSetLayerColor,
		Description: "Sets or removes the color a layer is drawn in, without touching its document. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needLayersWrite}, func(in colorArgs) (apiRequest, error) {
		return colorRequest(in, segLayers)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolDeleteLayer,
		Description: "Deletes a GeoJSON layer of a map version. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needLayersDelete}, func(in namedArgs) (apiRequest, error) {
		return request(http.MethodDelete, versionSegments(in.MapID, in.Version, segLayers, in.Name)...)
	})
}

// addGeoObjectTools registers the tools about a map version's geo objects.
func addGeoObjectTools(server *mcp.Server, api *apiClient) {
	addAPITool(server, api, &mcp.Tool{
		Name:        toolListGeoObjects,
		Description: "Lists a map version's geo objects (named points with an optional address and groups). All filters are optional and combine with AND.",
		Annotations: readOnly,
	}, []requirement{needGeoObjectsRead}, func(in listGeoObjectsArgs) (apiRequest, error) {
		req, err := request(http.MethodGet, versionSegments(in.MapID, in.Version, segGeoObjects)...)
		req.query = geoObjectQuery(in)

		return req, err
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolCreateGeoObject,
		Description: "Creates a geo object in a map version, and returns it. Synced maps can't be changed.",
		Annotations: additive,
	}, []requirement{needGeoObjectsWrite}, func(in createGeoObjectArgs) (apiRequest, error) {
		return jsonRequest(http.MethodPost, geoObjectBody{
			Name:         in.Name,
			ExternalID:   in.ExternalID,
			Latitude:     in.Latitude,
			Longitude:    in.Longitude,
			Street:       in.Street,
			HouseNumber:  in.HouseNumber,
			Postcode:     in.Postcode,
			City:         in.City,
			CityDistrict: in.CityDistrict,
			Groups:       in.Groups,
		}, versionSegments(in.MapID, in.Version, segGeoObjects)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolGetGeoObject,
		Description: "Gets one geo object.",
		Annotations: readOnly,
	}, []requirement{needGeoObjectsRead}, func(in geoObjectArgs) (apiRequest, error) {
		return request(http.MethodGet, versionSegments(in.MapID, in.Version, segGeoObjects, in.ObjectID)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name: toolUpdateGeoObject,
		Description: "Replaces all fields of a geo object, and returns it. Every field is replaced, so pass the current values " +
			"(see get_geo_object) of those to keep. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needGeoObjectsWrite}, func(in updateGeoObjectArgs) (apiRequest, error) {
		return jsonRequest(http.MethodPut, geoObjectBody{
			Name:         in.Name,
			ExternalID:   in.ExternalID,
			Latitude:     in.Latitude,
			Longitude:    in.Longitude,
			Street:       in.Street,
			HouseNumber:  in.HouseNumber,
			Postcode:     in.Postcode,
			City:         in.City,
			CityDistrict: in.CityDistrict,
			Groups:       in.Groups,
		}, versionSegments(in.MapID, in.Version, segGeoObjects, in.ObjectID)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolDeleteGeoObject,
		Description: "Deletes a geo object. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needGeoObjectsDelete}, func(in geoObjectArgs) (apiRequest, error) {
		return request(http.MethodDelete, versionSegments(in.MapID, in.Version, segGeoObjects, in.ObjectID)...)
	})
}

// addGeoObjectGroupTools registers the tools about the named groups a map
// version's geo objects can belong to. They count as part of the geo
// objects area.
func addGeoObjectGroupTools(server *mcp.Server, api *apiClient) {
	addAPITool(server, api, &mcp.Tool{
		Name:        toolListGeoObjectGroups,
		Description: "Lists the named groups (with their colors) a map version's geo objects can belong to.",
		Annotations: readOnly,
	}, []requirement{needGeoObjectsRead}, func(in versionArgs) (apiRequest, error) {
		return request(http.MethodGet, versionSegments(in.MapID, in.Version, segGeoObjectGroups)...)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolPutGeoObjectGroup,
		Description: "Creates a geo object group in a map version, or sets an existing group's color, and returns the group. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needGeoObjectsWrite}, func(in putGeoObjectGroupArgs) (apiRequest, error) {
		req, err := request(http.MethodPut, versionSegments(in.MapID, in.Version, segGeoObjectGroups, in.Name)...)
		req.query = url.Values{}
		setString(req.query, segColor, in.Color)

		return req, err
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolSetGeoObjectGroupColor,
		Description: "Sets or removes the color a geo object group is drawn in. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needGeoObjectsWrite}, func(in colorArgs) (apiRequest, error) {
		return colorRequest(in, segGeoObjectGroups)
	})

	addAPITool(server, api, &mcp.Tool{
		Name:        toolDeleteGeoObjectGroup,
		Description: "Deletes a geo object group; its geo objects stay, without the group. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needGeoObjectsDelete}, func(in namedArgs) (apiRequest, error) {
		return request(http.MethodDelete, versionSegments(in.MapID, in.Version, segGeoObjectGroups, in.Name)...)
	})
}

// addAPITool registers tool on server. A call first checks that the calling
// MCP token holds every grant in needs, then serves the REST request route
// builds from its arguments. A missing grant or an error from route (such
// as an empty id) becomes an error result the agent can act on.
func addAPITool[In any](server *mcp.Server, api *apiClient, tool *mcp.Tool, needs []requirement, route func(In) (apiRequest, error)) {
	mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		if err := checkGrants(ctx, needs); err != nil {
			return nil, nil, err
		}

		req, err := route(in)
		if err != nil {
			return nil, nil, err
		}

		result, err := api.do(ctx, req)

		return result, nil, err
	})
}

// request returns a bodiless request for method at the path made of
// segments (see apiPath).
func request(method string, segments ...string) (apiRequest, error) {
	path, err := apiPath(segments...)
	if err != nil {
		return apiRequest{}, err
	}

	return apiRequest{method: method, path: path}, nil
}

// queryRequest returns a GET request with query at the path made of
// segments.
func queryRequest(query url.Values, segments ...string) (apiRequest, error) {
	req, err := request(http.MethodGet, segments...)
	req.query = query

	return req, err
}

// jsonRequest returns a request for method at the path made of segments,
// with body encoded as JSON.
func jsonRequest(method string, body any, segments ...string) (apiRequest, error) {
	req, err := request(method, segments...)
	if err != nil {
		return apiRequest{}, err
	}

	req.body, err = json.Marshal(body)
	if err != nil {
		return apiRequest{}, fmt.Errorf("encode request body: %w", err)
	}

	req.contentType = contentTypeJSON

	return req, nil
}

// colorRequest returns the PUT .../{resource}/{name}/color request that sets
// (or, with no color, removes) the color of a layer or geo object group.
func colorRequest(in colorArgs, resource string) (apiRequest, error) {
	return jsonRequest(http.MethodPut, struct {
		Color *string `json:"color"`
	}{in.Color}, versionSegments(in.MapID, in.Version, resource, in.Name, segColor)...)
}

// mapSegments returns the path segments of mapID's sub-resource rest.
func mapSegments(mapID string, rest ...string) []string {
	return append([]string{"maps", mapID}, rest...)
}

// versionSegments returns the path segments of the sub-resource rest of
// mapID's version, which defaults to the current one.
func versionSegments(mapID, version string, rest ...string) []string {
	return append([]string{"maps", mapID, "version", versionOrCurrent(version)}, rest...)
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
