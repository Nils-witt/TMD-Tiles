package domain

import (
	"testing"

	"github.com/google/uuid"
)

func TestMCPGrantsOf(t *testing.T) {
	t.Parallel()

	listed := uuid.New()

	tests := []struct {
		name   string
		scopes []string
		want   func(MCPGrants) bool
	}{
		{name: "nothing", want: func(g MCPGrants) bool { return !g.Maps.Read && !g.CreateMaps && !g.MapAllowed(listed) }},
		{name: "write implies read", scopes: []string{ScopeLayersWrite}, want: func(g MCPGrants) bool { return g.Layers == MCPAccess{Read: true, Write: true} }},
		{name: "delete implies read", scopes: []string{ScopeGeoObjectsDelete}, want: func(g MCPGrants) bool { return g.GeoObjects == MCPAccess{Read: true, Delete: true} }},
		{name: "listed map", scopes: []string{MapScope(listed)}, want: func(g MCPGrants) bool { return g.MapAllowed(listed) && !g.MapAllowed(uuid.New()) }},
		{name: "all maps", scopes: []string{ScopeAllMaps}, want: func(g MCPGrants) bool { return g.MapAllowed(uuid.New()) }},
		{name: "create maps", scopes: []string{ScopeCreateMaps}, want: func(g MCPGrants) bool { return g.CreateMaps && !g.Maps.Read }},
		{name: "malformed map ignored", scopes: []string{"map:nope"}, want: func(g MCPGrants) bool { return len(g.MapIDs) == 0 }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if g := MCPGrantsOf(tt.scopes); !tt.want(g) {
				t.Errorf("MCPGrantsOf(%v) = %+v", tt.scopes, g)
			}
		})
	}
}
