// Package kittokens adapts tmd-kit's static tokens to the tile server.
// tmd-kit stores and checks the static API tokens ("tmd_tiles_api_…") and
// MCP tokens ("tmd_tiles_mcp_…"); this package makes their owners, OIDC
// subjects or "service:<client>", the tile server's accounts, and defines
// what an MCP token may be granted.
//
// An MCP token is granted access per area ("maps:read", "layers:write",
// "geo-objects:delete", …), "maps:create", and the maps it reaches: each one
// ("map:<uuid>") or every map its owner sees ("maps:*"). Like before tmd-kit,
// it acts as its owner, so the REST handlers apply the owner's current rights
// on every request; the Authorizer also drops the grants the owner no longer
// holds at all.
package kittokens

import (
	"slices"
	"strings"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/tokens/mcptoken"
)

// Service is the tile server's short name in tokens ("tmd_tiles_…").
const Service = "tiles"

// The scopes an MCP token may be granted. Write and delete each imply read.
const (
	ScopeMapsRead          = "maps:read"
	ScopeMapsWrite         = "maps:write"
	ScopeMapsDelete        = "maps:delete"
	ScopeLayersRead        = "layers:read"
	ScopeLayersWrite       = "layers:write"
	ScopeLayersDelete      = "layers:delete"
	ScopeGeoObjectsRead    = "geo-objects:read"
	ScopeGeoObjectsWrite   = "geo-objects:write"
	ScopeGeoObjectsDelete  = "geo-objects:delete"
	ScopeCreateMaps        = "maps:create"
	ScopeAllMaps           = "maps:*"
	ScopeMap               = "map:{id}"
	mapScopePrefix         = "map:"
	scopeDescriptionSuffix = " Write and delete each imply read."
)

// Scopes returns what an MCP token of the tile server may be granted.
func Scopes() []mcptoken.Scope {
	return []mcptoken.Scope{
		{Name: ScopeMapsRead, Description: "Read maps, their versions, aliases and owner."},
		{Name: ScopeMapsWrite, Description: "Change maps, their versions, aliases and owner." + scopeDescriptionSuffix},
		{Name: ScopeMapsDelete, Description: "Delete maps and their versions." + scopeDescriptionSuffix},
		{Name: ScopeLayersRead, Description: "Read the GeoJSON layers of map versions."},
		{Name: ScopeLayersWrite, Description: "Create and change GeoJSON layers." + scopeDescriptionSuffix},
		{Name: ScopeLayersDelete, Description: "Delete GeoJSON layers." + scopeDescriptionSuffix},
		{Name: ScopeGeoObjectsRead, Description: "Read geo objects and their groups."},
		{Name: ScopeGeoObjectsWrite, Description: "Create and change geo objects and their groups." + scopeDescriptionSuffix},
		{Name: ScopeGeoObjectsDelete, Description: "Delete geo objects and their groups." + scopeDescriptionSuffix},
		{Name: ScopeCreateMaps, Description: "Create maps, and copy them with read access to maps. The token then reaches the new map."},
		{Name: ScopeAllMaps, Description: "Reach every map the owner sees."},
		{Name: ScopeMap, Description: "Reach the map {id} (its UUID), if the owner sees it."},
	}
}

// MapScope is the grant to reach the map id.
func MapScope(id uuid.UUID) string {
	return mapScopePrefix + id.String()
}

// cutMapScope returns what follows "map:" in scope; isMap is false for any
// other grant.
func cutMapScope(scope string) (rest string, isMap bool) {
	return strings.CutPrefix(scope, mapScopePrefix)
}

// mapOfScope returns the map a "map:<uuid>" grant reaches; ok is false for
// any other grant.
func mapOfScope(scope string) (uuid.UUID, bool) {
	rest, isMap := cutMapScope(scope)
	if !isMap {
		return uuid.UUID{}, false
	}

	id, err := uuid.Parse(rest)

	return id, err == nil
}

// Access is what an MCP token may do within one area.
type Access struct {
	Read   bool
	Write  bool
	Delete bool
}

// Grants are an MCP token's scopes as the MCP tools check them.
type Grants struct {
	Maps       Access
	Layers     Access
	GeoObjects Access
	CreateMaps bool
	// AllMaps reaches every map the owner sees; MapIDs then doesn't matter.
	AllMaps bool
	MapIDs  []uuid.UUID
}

// MapAllowed ignores areas.
func (g Grants) MapAllowed(mapID uuid.UUID) bool {
	return g.AllMaps || slices.Contains(g.MapIDs, mapID)
}

// GrantsOf reads scopes, ignoring any it doesn't know.
func GrantsOf(scopes []string) Grants {
	has := func(scope string) bool { return slices.Contains(scopes, scope) }
	access := func(read, write, del string) Access {
		w, d := has(write), has(del)
		return Access{Read: has(read) || w || d, Write: w, Delete: d}
	}

	g := Grants{
		Maps:       access(ScopeMapsRead, ScopeMapsWrite, ScopeMapsDelete),
		Layers:     access(ScopeLayersRead, ScopeLayersWrite, ScopeLayersDelete),
		GeoObjects: access(ScopeGeoObjectsRead, ScopeGeoObjectsWrite, ScopeGeoObjectsDelete),
		CreateMaps: has(ScopeCreateMaps),
		AllMaps:    has(ScopeAllMaps),
	}

	for _, sc := range scopes {
		if id, ok := mapOfScope(sc); ok {
			g.MapIDs = append(g.MapIDs, id)
		}
	}

	return g
}
