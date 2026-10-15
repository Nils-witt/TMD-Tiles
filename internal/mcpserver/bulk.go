package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxBulkItems caps the objects one bulk tool call may carry. Each item is a
// separate REST request, and the combined results must still fit
// maxResultBytes, so a larger batch is better split by the agent.
const maxBulkItems = 100

// bulkCreateGeoObject is one object of create_geo_objects. Its fields
// match geoObjectBody's, in order, so it converts to one directly.
type bulkCreateGeoObject struct {
	Name         string   `json:"name"                   jsonschema:"the object's name"`
	ExternalID   string   `json:"externalId,omitempty"   jsonschema:"an id from another system"`
	Latitude     float64  `json:"latitude"               jsonschema:"latitude in degrees (WGS 84)"`
	Longitude    float64  `json:"longitude"              jsonschema:"longitude in degrees (WGS 84)"`
	Street       string   `json:"street,omitempty"       jsonschema:"street name"`
	HouseNumber  string   `json:"housenumber,omitempty"  jsonschema:"house number"`
	Postcode     string   `json:"postcode,omitempty"     jsonschema:"postcode"`
	City         string   `json:"city,omitempty"         jsonschema:"city"`
	CityDistrict string   `json:"cityDistrict,omitempty" jsonschema:"city district"`
	Groups       []string `json:"groups,omitempty"       jsonschema:"names of existing geo object groups (see list_geo_object_groups) the object belongs to"`
}

// bulkUpdateGeoObject is one object of update_geo_objects. Like
// update_geo_object, every field is replaced.
type bulkUpdateGeoObject struct {
	ObjectID     string   `json:"objectId"     jsonschema:"the geo object's UUID, as returned by list_geo_objects"`
	Name         string   `json:"name"         jsonschema:"the object's name"`
	Latitude     float64  `json:"latitude"     jsonschema:"latitude in degrees (WGS 84)"`
	Longitude    float64  `json:"longitude"    jsonschema:"longitude in degrees (WGS 84)"`
	ExternalID   string   `json:"externalId"   jsonschema:"an id from another system, or empty"`
	Street       string   `json:"street"       jsonschema:"street name, or empty"`
	HouseNumber  string   `json:"housenumber"  jsonschema:"house number, or empty"`
	Postcode     string   `json:"postcode"     jsonschema:"postcode, or empty"`
	City         string   `json:"city"         jsonschema:"city, or empty"`
	CityDistrict string   `json:"cityDistrict" jsonschema:"city district, or empty"`
	Groups       []string `json:"groups"       jsonschema:"names of existing geo object groups the object belongs to, or empty"`
}

type createGeoObjectsArgs struct {
	MapID   string                `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string                `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Objects []bulkCreateGeoObject `json:"objects"           jsonschema:"the geo objects to create, at most 100"`
}

type updateGeoObjectsArgs struct {
	MapID   string                `json:"mapId"             jsonschema:"the map's UUID, as returned by list_maps"`
	Version string                `json:"version,omitempty" jsonschema:"a version number, a version alias or \"current\" (the default)"`
	Objects []bulkUpdateGeoObject `json:"objects"           jsonschema:"the geo objects to replace, at most 100"`
}

// bulkItemResult reports one item of a bulk call: the REST response on
// success, or the error that item failed with.
type bulkItemResult struct {
	Index  int    `json:"index"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

// addBulkGeoObjectTools registers the tools that create or replace many geo
// objects of one map version in a single call. They add no REST endpoint:
// each item is served by the same handler as create_geo_object or
// update_geo_object, so authorization, validation, audit logging and change
// events are exactly those of single calls.
func addBulkGeoObjectTools(server *mcp.Server, api *apiClient) {
	addBulkAPITool(server, api, &mcp.Tool{
		Name: toolCreateGeoObjects,
		Description: "Creates up to 100 geo objects in a map version and returns one entry per object, in order, " +
			"with the created object or the error it failed with. Objects are created one by one, not atomically: " +
			"check every entry and retry only the failed ones. Synced maps can't be changed.",
		Annotations: additive,
	}, []requirement{needGeoObjectsWrite}, func(in createGeoObjectsArgs) ([]apiRequest, error) {
		return bulkRequests(in.Objects, func(o bulkCreateGeoObject) (apiRequest, error) {
			return jsonRequest(http.MethodPost, geoObjectBody(o), versionSegments(in.MapID, in.Version, segGeoObjects)...)
		})
	})

	addBulkAPITool(server, api, &mcp.Tool{
		Name: toolUpdateGeoObjects,
		Description: "Replaces all fields of up to 100 geo objects of a map version and returns one entry per object, in order, " +
			"with the updated object or the error it failed with. Every field is replaced, so pass the current values " +
			"(see list_geo_objects) of those to keep. Objects are updated one by one, not atomically: check every entry " +
			"and retry only the failed ones. Synced maps can't be changed.",
		Annotations: destructive,
	}, []requirement{needGeoObjectsWrite}, func(in updateGeoObjectsArgs) ([]apiRequest, error) {
		return bulkRequests(in.Objects, func(o bulkUpdateGeoObject) (apiRequest, error) {
			return jsonRequest(http.MethodPut, geoObjectBody{
				Name:         o.Name,
				ExternalID:   o.ExternalID,
				Latitude:     o.Latitude,
				Longitude:    o.Longitude,
				Street:       o.Street,
				HouseNumber:  o.HouseNumber,
				Postcode:     o.Postcode,
				City:         o.City,
				CityDistrict: o.CityDistrict,
				Groups:       o.Groups,
			}, versionSegments(in.MapID, in.Version, segGeoObjects, o.ObjectID)...)
		})
	})
}

// bulkRequests turns items into one request each with route, refusing an
// empty or oversized batch and any item route rejects, before any request
// runs, so a malformed batch changes nothing.
func bulkRequests[T any](items []T, route func(T) (apiRequest, error)) ([]apiRequest, error) {
	if len(items) == 0 || len(items) > maxBulkItems {
		return nil, fmt.Errorf("objects must hold between 1 and %d items, got %d", maxBulkItems, len(items))
	}

	reqs := make([]apiRequest, 0, len(items))

	for i, item := range items {
		req, err := route(item)
		if err != nil {
			return nil, fmt.Errorf("objects[%d]: %w", i, err)
		}

		reqs = append(reqs, req)
	}

	return reqs, nil
}

// addBulkAPITool is addAPITool for tools whose call becomes several REST
// requests. They run in order, and a failing one doesn't stop the rest; the
// result is a JSON array with one bulkItemResult per request.
func addBulkAPITool[In any](server *mcp.Server, api *apiClient, tool *mcp.Tool, needs []requirement, route func(In) ([]apiRequest, error)) {
	mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		if err := checkGrants(ctx, needs); err != nil {
			return nil, nil, err
		}

		reqs, err := route(in)
		if err != nil {
			return nil, nil, err
		}

		results := make([]bulkItemResult, 0, len(reqs))
		for i, req := range reqs {
			results = append(results, bulkItem(ctx, api, i, req))
		}

		text, err := json.Marshal(results)
		if err != nil {
			return nil, nil, fmt.Errorf("encode results: %w", err)
		}

		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil, nil
	})
}

// bulkItem serves the request of item index and reports its outcome. A
// JSON response is embedded as is rather than as an escaped string.
func bulkItem(ctx context.Context, api *apiClient, index int, req apiRequest) bulkItemResult {
	res, err := api.do(ctx, req)
	if err != nil {
		return bulkItemResult{Index: index, Error: err.Error()}
	}

	var text string

	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			text = tc.Text
		}
	}

	if res.IsError {
		return bulkItemResult{Index: index, Error: text}
	}

	if json.Valid([]byte(text)) {
		return bulkItemResult{Index: index, Result: json.RawMessage(text)}
	}

	return bulkItemResult{Index: index, Result: text}
}
