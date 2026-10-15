package mcpserver

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"nilswitt.dev/tileserve-go/internal/auth"
)

const (
	testUser = "alice"

	// Tool argument names shared by many test cases.
	argMapID = "mapId"
	argName  = "name"
)

// echoHandler stands in for every REST handler: it reports the route it was
// reached by, the request's escaped path and query, the {name} path value
// and the authenticated user, so a test can see exactly what a tool asked
// for and as whom.
var echoHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	_, _ = fmt.Fprintf(w, "%s|%s|%s|%s|%s", r.Pattern, r.URL.EscapedPath(), r.URL.RawQuery, r.PathValue("name"), auth.UsernameFromContext(r.Context()))
})

func echoHandlers() Handlers {
	return Handlers{
		ListMaps:            echoHandler,
		GetMap:              echoHandler,
		ListMapVersions:     echoHandler,
		ListMapAliases:      echoHandler,
		GetMapVersionBounds: echoHandler,
		ListLayers:          echoHandler,
		GetLayer:            echoHandler,
		ListGeoObjects:      echoHandler,
		GetGeoObject:        echoHandler,
		ListGeoObjectGroups: echoHandler,
	}
}

// connect serves NewHandler(h) behind a stand-in for auth.Middleware that
// authenticates every request as testUser, and returns a client session
// connected to it.
func connect(t *testing.T, h Handlers) *mcp.ClientSession {
	t.Helper()

	handler := NewHandler(h)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(auth.ContextWithUsername(r.Context(), testUser)))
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

// resultText returns the text of a tool result's single text content.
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

func TestNewHandlerListsReadOnlyTools(t *testing.T) {
	t.Parallel()

	session := connect(t, echoHandlers())

	res, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}

	if len(res.Tools) != 10 {
		t.Errorf("got %d tools, want 10", len(res.Tools))
	}

	for _, tool := range res.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("tool %q isn't annotated read-only", tool.Name)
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

	session := connect(t, h)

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

			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.args})
			if err != nil {
				t.Fatalf("call %s: %v", tt.tool, err)
			}

			if !res.IsError {
				t.Fatalf("call %s: got success %q, want an error result", tt.tool, resultText(t, res))
			}

			if got := resultText(t, res); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAPIClientGetRequiresUser(t *testing.T) {
	t.Parallel()

	called := false
	api := &apiClient{mux: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })}

	if _, err := api.get(context.Background(), "/maps", url.Values{}); err == nil {
		t.Error("got no error for an unauthenticated context")
	}

	if called {
		t.Error("handler ran for an unauthenticated context")
	}
}
