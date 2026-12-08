package domain

import (
	"slices"
	"strings"

	"github.com/google/uuid"
)

// The scopes an MCP token may be granted. Write and delete each imply read.
const (
	ScopeMapsRead         = "maps:read"
	ScopeMapsWrite        = "maps:write"
	ScopeMapsDelete       = "maps:delete"
	ScopeLayersRead       = "layers:read"
	ScopeLayersWrite      = "layers:write"
	ScopeLayersDelete     = "layers:delete"
	ScopeGeoObjectsRead   = "geo-objects:read"
	ScopeGeoObjectsWrite  = "geo-objects:write"
	ScopeGeoObjectsDelete = "geo-objects:delete"
	ScopeCreateMaps       = "maps:create"
	ScopeAllMaps          = "maps:*"
	ScopeMap              = "map:{id}"
	mapScopePrefix        = "map:"
)

// MapScope is the grant to reach the map id.
func MapScope(id uuid.UUID) string {
	return mapScopePrefix + id.String()
}

// CutMapScope returns what follows "map:" in scope; isMap is false for any
// other grant.
func CutMapScope(scope string) (rest string, isMap bool) {
	return strings.CutPrefix(scope, mapScopePrefix)
}

// mapOfScope returns the map a "map:<uuid>" grant reaches; ok is false for
// any other grant.
func mapOfScope(scope string) (uuid.UUID, bool) {
	rest, isMap := CutMapScope(scope)
	if !isMap {
		return uuid.UUID{}, false
	}

	id, err := uuid.Parse(rest)

	return id, err == nil
}

// MCPAccess is what an MCP token may do within one area.
type MCPAccess struct {
	Read   bool
	Write  bool
	Delete bool
}

// MCPGrants are an MCP token's scopes as the MCP tools check them.
type MCPGrants struct {
	Maps       MCPAccess
	Layers     MCPAccess
	GeoObjects MCPAccess
	CreateMaps bool
	// AllMaps reaches every map the owner sees; MapIDs then doesn't matter.
	AllMaps bool
	MapIDs  []uuid.UUID
}

// MapAllowed ignores areas.
func (g MCPGrants) MapAllowed(mapID uuid.UUID) bool {
	return g.AllMaps || slices.Contains(g.MapIDs, mapID)
}

// MCPGrantsOf reads scopes, ignoring any it doesn't know.
func MCPGrantsOf(scopes []string) MCPGrants {
	has := func(scope string) bool { return slices.Contains(scopes, scope) }
	access := func(read, write, del string) MCPAccess {
		w, d := has(write), has(del)
		return MCPAccess{Read: has(read) || w || d, Write: w, Delete: d}
	}

	g := MCPGrants{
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
