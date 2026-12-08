package mcpserver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"nilswitt.dev/tmd-kit/tokens/mcptoken"

	"nilswitt.dev/tmd-tiles/internal/auth"
	"nilswitt.dev/tmd-tiles/internal/kittokens"
)

const (
	testUser = "alice"

	argMapID = "mapId"
	argName  = "name"
)

var fullAccess = kittokens.Grants{
	Maps:       kittokens.Access{Read: true, Write: true, Delete: true},
	Layers:     kittokens.Access{Read: true, Write: true, Delete: true},
	GeoObjects: kittokens.Access{Read: true, Write: true, Delete: true},
	CreateMaps: true,
	AllMaps:    true,
}

// echoHandler stands in for every REST handler, echoing what a tool asked for
// and as whom.
var echoHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	_, _ = fmt.Fprintf(w, "%s|%s|%s|%s|%s|%s|%s", r.Pattern, r.URL.EscapedPath(), r.URL.RawQuery, r.PathValue("name"),
		auth.UsernameFromContext(r.Context()), r.Header.Get("Content-Type"), body)
})

func echoHandlers() Handlers {
	return Handlers{
		ListMaps:               echoHandler,
		CreateMap:              echoHandler,
		GetMap:                 echoHandler,
		UpdateMap:              echoHandler,
		DeleteMap:              echoHandler,
		CopyMap:                echoHandler,
		GetMapOwner:            echoHandler,
		SetMapOwner:            echoHandler,
		ListMapVersions:        echoHandler,
		GetMapVersionBounds:    echoHandler,
		DeleteMapVersion:       echoHandler,
		ListMapAliases:         echoHandler,
		GetMapAlias:            echoHandler,
		SetMapAlias:            echoHandler,
		DeleteMapAlias:         echoHandler,
		ListLayers:             echoHandler,
		GetLayer:               echoHandler,
		PutLayer:               echoHandler,
		SetLayerColor:          echoHandler,
		DeleteLayer:            echoHandler,
		ListGeoObjects:         echoHandler,
		CreateGeoObject:        echoHandler,
		GetGeoObject:           echoHandler,
		UpdateGeoObject:        echoHandler,
		DeleteGeoObject:        echoHandler,
		ListGeoObjectGroups:    echoHandler,
		PutGeoObjectGroup:      echoHandler,
		SetGeoObjectGroupColor: echoHandler,
		DeleteGeoObjectGroup:   echoHandler,
	}
}

func connect(t *testing.T, h Handlers, grants kittokens.Grants) *mcp.ClientSession {
	t.Helper()

	return connectAs(t, h, func(ctx context.Context) context.Context {
		return auth.ContextWithMCPToken(ctx, testUser, mcptoken.Token{ID: "t1", Scopes: scopesOf(grants)})
	})
}

// scopesOf returns the scopes kittokens.GrantsOf reads as g.
func scopesOf(g kittokens.Grants) []string {
	var scopes []string

	add := func(on bool, scope string) {
		if on {
			scopes = append(scopes, scope)
		}
	}

	add(g.Maps.Read, kittokens.ScopeMapsRead)
	add(g.Maps.Write, kittokens.ScopeMapsWrite)
	add(g.Maps.Delete, kittokens.ScopeMapsDelete)
	add(g.Layers.Read, kittokens.ScopeLayersRead)
	add(g.Layers.Write, kittokens.ScopeLayersWrite)
	add(g.Layers.Delete, kittokens.ScopeLayersDelete)
	add(g.GeoObjects.Read, kittokens.ScopeGeoObjectsRead)
	add(g.GeoObjects.Write, kittokens.ScopeGeoObjectsWrite)
	add(g.GeoObjects.Delete, kittokens.ScopeGeoObjectsDelete)
	add(g.CreateMaps, kittokens.ScopeCreateMaps)
	add(g.AllMaps, kittokens.ScopeAllMaps)

	for _, id := range g.MapIDs {
		scopes = append(scopes, kittokens.MapScope(id))
	}

	return scopes
}

func connectAs(t *testing.T, h Handlers, authenticate func(context.Context) context.Context) *mcp.ClientSession {
	t.Helper()

	handler := NewHandler(h)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(authenticate(r.Context())))
	}))
	t.Cleanup(srv.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)

	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	t.Cleanup(func() { _ = session.Close() })

	return session
}

func resultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()

	if len(res.Content) != 1 {
		t.Fatalf("got %d content items, want 1", len(res.Content))
	}

	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("got content %T, want *mcp.TextContent", res.Content[0])
	}

	return text.Text
}

func callTool(t *testing.T, session *mcp.ClientSession, tool string, args map[string]any) *mcp.CallToolResult {
	t.Helper()

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", tool, err)
	}

	return res
}

func TestNewHandlerListsAllTools(t *testing.T) {
	t.Parallel()

	// Even a token without any grant sees every tool; calling one it lacks
	// the grants for fails instead (see TestToolGrants).
	session := connect(t, echoHandlers(), kittokens.Grants{})

	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}

	if len(res.Tools) != 31 {
		t.Errorf("got %d tools, want 31", len(res.Tools))
	}

	for _, tool := range res.Tools {
		reads := strings.HasPrefix(tool.Name, "list_") || strings.HasPrefix(tool.Name, "get_")

		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint != reads {
			t.Errorf("tool %q: annotations %+v, want read-only = %v", tool.Name, tool.Annotations, reads)
		}
	}
}

func TestToolErrors(t *testing.T) {
	t.Parallel()

	h := echoHandlers()
	h.GetMap = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "map not found", http.StatusNotFound)
	})
	h.GetLayer = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", maxResultBytes+1)))
	})
	h.ListLayers = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})

	session := connect(t, h, fullAccess)

	tests := []struct {
		name string
		tool string
		args map[string]any
		want string
	}{
		{
			name: "handler error status and message reach the agent",
			tool: toolGetMap,
			args: map[string]any{argMapID: "m1"},
			want: "map not found (HTTP 404)",
		},
		{
			name: "dot-dot segment is refused",
			tool: toolGetMap,
			args: map[string]any{argMapID: ".."},
			want: errEmptySegment.Error(),
		},
		{
			name: "empty segment is refused",
			tool: toolGetLayer,
			args: map[string]any{argMapID: "m1", argName: ""},
			want: errEmptySegment.Error(),
		},
		{
			name: "empty segment in a request with a body is refused",
			tool: toolSetMapAlias,
			args: map[string]any{argMapID: "m1", "alias": "", "version": "1"},
			want: errEmptySegment.Error(),
		},
		{
			name: "oversized result is refused",
			tool: toolGetLayer,
			args: map[string]any{argMapID: "m1", argName: "big"},
			want: fmt.Sprintf("result exceeds %d bytes; narrow the query (e.g. with filters or a bounding box)", maxResultBytes),
		},
		{
			name: "handler panic is recovered",
			tool: toolListLayers,
			args: map[string]any{argMapID: "m1"},
			want: "internal error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res := callTool(t, session, tt.tool, tt.args)
			if !res.IsError {
				t.Fatalf("call %s: got success %q, want an error result", tt.tool, resultText(t, res))
			}

			if got := resultText(t, res); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestToolResultWithoutBody(t *testing.T) {
	t.Parallel()

	h := echoHandlers()
	h.DeleteMap = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	res := callTool(t, connect(t, h, fullAccess), toolDeleteMap, map[string]any{argMapID: "m1"})
	if res.IsError {
		t.Fatalf("got error result %q", resultText(t, res))
	}

	if got, want := resultText(t, res), "OK (HTTP 204)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestToolsRefuseCallsWithoutMCPToken(t *testing.T) {
	t.Parallel()

	// A login, API-key or OIDC token never gets this far (see
	// auth.MCPTokenMiddleware), but if one did, it must not act as its user.
	session := connectAs(t, echoHandlers(), func(ctx context.Context) context.Context {
		return auth.ContextWithUsername(ctx, testUser)
	})

	res := callTool(t, session, toolListMaps, map[string]any{})
	if !res.IsError || resultText(t, res) != errNotAuthenticated.Error() {
		t.Errorf("got %+v, want an error result %q", res, errNotAuthenticated)
	}
}

func TestAPIClientDoRequiresUser(t *testing.T) {
	t.Parallel()

	called := false
	api := &apiClient{mux: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })}

	if _, err := api.do(context.Background(), apiRequest{method: http.MethodGet, path: "/maps"}); err == nil {
		t.Error("got no error for an unauthenticated context")
	}

	if called {
		t.Error("handler ran for an unauthenticated context")
	}
}
