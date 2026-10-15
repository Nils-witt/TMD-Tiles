package mcpserver

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestToolsRouteToRESTHandlers(t *testing.T) {
	t.Parallel()

	session := connect(t, echoHandlers())

	tests := []struct {
		name string
		tool string
		args map[string]any
		want string
	}{
		{
			name: "list maps without filters",
			tool: "list_maps",
			args: map[string]any{},
			want: "GET /maps|/maps|||alice",
		},
		{
			name: "list maps with filters",
			tool: "list_maps",
			args: map[string]any{argName: "city plan", "visibleToAll": false},
			want: "GET /maps|/maps|name=city+plan&visibleToAll=false||alice",
		},
		{
			name: "get map",
			tool: "get_map",
			args: map[string]any{argMapID: "m1"},
			want: "GET /maps/{id}|/maps/m1|||alice",
		},
		{
			name: "list map versions",
			tool: "list_map_versions",
			args: map[string]any{argMapID: "m1"},
			want: "GET /maps/{id}/versions|/maps/m1/versions|||alice",
		},
		{
			name: "list map aliases",
			tool: "list_map_aliases",
			args: map[string]any{argMapID: "m1"},
			want: "GET /maps/{id}/aliases|/maps/m1/aliases|||alice",
		},
		{
			name: "version defaults to current",
			tool: "get_map_version_bounds",
			args: map[string]any{argMapID: "m1"},
			want: "GET /maps/{id}/version/{version}/bounds|/maps/m1/version/current/bounds|||alice",
		},
		{
			name: "explicit version",
			tool: "list_layers",
			args: map[string]any{argMapID: "m1", "version": "3"},
			want: "GET /maps/{id}/version/{version}/layers|/maps/m1/version/3/layers|||alice",
		},
		{
			name: "layer name with a slash stays one segment",
			tool: "get_layer",
			args: map[string]any{argMapID: "m1", "version": "stable", argName: "a/b?c"},
			want: "GET /maps/{id}/version/{version}/layers/{name}|/maps/m1/version/stable/layers/a%2Fb%3Fc||a/b?c|alice",
		},
		{
			name: "geo object filters and bounding box",
			tool: "list_geo_objects",
			args: map[string]any{argMapID: "m1", "city": "Bonn", "minLat": 50.5, "maxLat": 51, "minLon": 7, "maxLon": 7.25},
			want: "GET /maps/{id}/version/{version}/geo-objects|/maps/m1/version/current/geo-objects|city=Bonn&maxLat=51&maxLon=7.25&minLat=50.5&minLon=7||alice",
		},
		{
			name: "get geo object",
			tool: "get_geo_object",
			args: map[string]any{argMapID: "m1", "objectId": "o1"},
			want: "GET /maps/{id}/version/{version}/geo-objects/{objectId}|/maps/m1/version/current/geo-objects/o1|||alice",
		},
		{
			name: "list geo object groups",
			tool: "list_geo_object_groups",
			args: map[string]any{argMapID: "m1"},
			want: "GET /maps/{id}/version/{version}/geo-object-groups|/maps/m1/version/current/geo-object-groups|||alice",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.args})
			if err != nil {
				t.Fatalf("call %s: %v", tt.tool, err)
			}

			if res.IsError {
				t.Fatalf("call %s: error result %q", tt.tool, resultText(t, res))
			}

			if got := resultText(t, res); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
