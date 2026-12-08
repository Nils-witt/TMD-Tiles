// Package kittokens adapts tmd-kit's static tokens to the tile server.
// tmd-kit stores and checks the static API tokens ("tmd_tiles_api_…") and
// MCP tokens ("tmd_tiles_mcp_…"); this package makes their owners, OIDC
// subjects or "service:<client>", the tile server's accounts, and offers
// tmd-kit the scopes an MCP token may be granted (their names and meaning
// are domain's MCP scopes).
//
// An MCP token is granted access per area ("maps:read", "layers:write",
// "geo-objects:delete", …), "maps:create", and the maps it reaches: each one
// ("map:<uuid>") or every map its owner sees ("maps:*"). Like before tmd-kit,
// it acts as its owner, so the REST handlers apply the owner's current rights
// on every request; the Authorizer also drops the grants the owner no longer
// holds at all.
package kittokens

import (
	"nilswitt.dev/tmd-kit/tokens/mcptoken"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// Service is the tile server's short name in tokens ("tmd_tiles_…").
const Service = "tiles"

const scopeDescriptionSuffix = " Write and delete each imply read."

// Scopes returns what an MCP token of the tile server may be granted.
func Scopes() []mcptoken.Scope {
	return []mcptoken.Scope{
		{Name: domain.ScopeMapsRead, Description: "Read maps, their versions, aliases and owner."},
		{Name: domain.ScopeMapsWrite, Description: "Change maps, their versions, aliases and owner." + scopeDescriptionSuffix},
		{Name: domain.ScopeMapsDelete, Description: "Delete maps and their versions." + scopeDescriptionSuffix},
		{Name: domain.ScopeLayersRead, Description: "Read the GeoJSON layers of map versions."},
		{Name: domain.ScopeLayersWrite, Description: "Create and change GeoJSON layers." + scopeDescriptionSuffix},
		{Name: domain.ScopeLayersDelete, Description: "Delete GeoJSON layers." + scopeDescriptionSuffix},
		{Name: domain.ScopeGeoObjectsRead, Description: "Read geo objects and their groups."},
		{Name: domain.ScopeGeoObjectsWrite, Description: "Create and change geo objects and their groups." + scopeDescriptionSuffix},
		{Name: domain.ScopeGeoObjectsDelete, Description: "Delete geo objects and their groups." + scopeDescriptionSuffix},
		{Name: domain.ScopeCreateMaps, Description: "Create maps, and copy them with read access to maps. The token then reaches the new map."},
		{Name: domain.ScopeAllMaps, Description: "Reach every map the owner sees."},
		{Name: domain.ScopeMap, Description: "Reach the map {id} (its UUID), if the owner sees it."},
	}
}
