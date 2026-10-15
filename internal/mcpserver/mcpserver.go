// Package mcpserver exposes a read-only Model Context Protocol (MCP) server,
// letting AI agents browse the maps, versions, GeoJSON layers and geo objects
// the calling user can see.
//
// Every tool is a thin adapter over an existing REST GET handler: the tool
// call becomes an in-process GET request against those handlers, carrying the
// MCP request's already-authenticated context. Authorization (map visibility,
// version visibility, per-map and group grants, API-key scopes) therefore
// lives in exactly one place, the webserver package, and can't drift between
// the REST API and MCP. Only GET handlers are ever handed to this package, so
// no tool can change data, whatever an agent is prompted to do.
package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/version"
)

const (
	// maxRequestBodyBytes caps an MCP request body. Tool arguments are a few
	// ids and filters, so this is generous.
	maxRequestBodyBytes = 1 << 20

	// maxResultBytes caps the REST response a tool returns to the agent. A
	// result this large already fills a model's context; a bigger one (most
	// likely a large GeoJSON layer or an unfiltered geo object list) is
	// refused with a hint to narrow the query instead of being truncated
	// into invalid JSON.
	maxResultBytes = 2 << 20

	instructions = "tileserve-go hosts maps made of versioned tile pyramids, " +
		"each version carrying GeoJSON layers and geo objects (named points " +
		"with an address). Start with list_maps to find a map's id, then use " +
		"its id with the other tools. A version is a number, an alias (see " +
		"list_map_aliases) or \"current\" (the default). All tools are " +
		"read-only and only see what the authenticated user may see."
)

// errEmptySegment is returned for a map id, version, layer name or object id
// that can't stand as one URL path segment.
var errEmptySegment = errors.New(`ids, versions and names must not be empty, "." or ".."`)

// Handlers are the REST GET handlers the tools delegate to, without any auth
// middleware: NewHandler's caller authenticates the MCP request itself. Each
// one must be read-only. A nil field panics in NewHandler.
type Handlers struct {
	ListMaps            http.Handler // GET /maps
	GetMap              http.Handler // GET /maps/{id}
	ListMapVersions     http.Handler // GET /maps/{id}/versions
	ListMapAliases      http.Handler // GET /maps/{id}/aliases
	GetMapVersionBounds http.Handler // GET /maps/{id}/version/{version}/bounds
	ListLayers          http.Handler // GET /maps/{id}/version/{version}/layers
	GetLayer            http.Handler // GET /maps/{id}/version/{version}/layers/{name}
	ListGeoObjects      http.Handler // GET /maps/{id}/version/{version}/geo-objects
	GetGeoObject        http.Handler // GET /maps/{id}/version/{version}/geo-objects/{objectId}
	ListGeoObjectGroups http.Handler // GET /maps/{id}/version/{version}/geo-object-groups
}

// NewHandler returns the Streamable HTTP endpoint of the MCP server. It must
// be wrapped in auth.Middleware with a token required: tools act as the user
// in the request context and refuse to run without one.
//
// The server is stateless: each POST is handled on its own, with no
// Mcp-Session-Id. That is what lets tools see the request's context (and so
// its authenticated user) at all, and it also means a session can't outlive
// the token that opened it or be picked up by another user.
//
// Localhost DNS-rebinding protection is off. It would reject every request
// forwarded by a reverse proxy on the same host (loopback local address,
// public Host header), and it guards against a threat that doesn't apply: a
// rebinding page has no way to attach the bearer token this endpoint
// requires.
func NewHandler(h Handlers) http.Handler {
	api := &apiClient{mux: newAPIMux(h)}

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "tileserve-go",
		Title:   "tileserve-go",
		Version: serverVersion(),
	}, &mcp.ServerOptions{Instructions: instructions})

	addTools(server, api)

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		DisableLocalhostProtection: true,
		MaxRequestBodyBytes:        maxRequestBodyBytes,
	})
}

// serverVersion is the version reported to MCP clients: the release tag, or
// the commit for an untagged build.
func serverVersion() string {
	if version.Version != "" {
		return version.Version
	}

	return "dev-" + version.Commit
}

// newAPIMux routes the tools' internal requests to h, using the same
// patterns as the public routes so the handlers' r.PathValue calls work
// unchanged.
func newAPIMux(h Handlers) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /maps", h.ListMaps)
	mux.Handle("GET /maps/{id}", h.GetMap)
	mux.Handle("GET /maps/{id}/versions", h.ListMapVersions)
	mux.Handle("GET /maps/{id}/aliases", h.ListMapAliases)
	mux.Handle("GET /maps/{id}/version/{version}/bounds", h.GetMapVersionBounds)
	mux.Handle("GET /maps/{id}/version/{version}/layers", h.ListLayers)
	mux.Handle("GET /maps/{id}/version/{version}/layers/{name}", h.GetLayer)
	mux.Handle("GET /maps/{id}/version/{version}/geo-objects", h.ListGeoObjects)
	mux.Handle("GET /maps/{id}/version/{version}/geo-objects/{objectId}", h.GetGeoObject)
	mux.Handle("GET /maps/{id}/version/{version}/geo-object-groups", h.ListGeoObjectGroups)

	return mux
}

// apiPath joins segments into an absolute URL path, escaping each one so a
// tool argument containing "/" or "?" stays inside its own segment instead
// of reaching a different route. "." and ".." are refused outright, since
// ServeMux would redirect the cleaned path rather than serve it.
func apiPath(segments ...string) (string, error) {
	var b strings.Builder

	for _, s := range segments {
		if s == "" || s == "." || s == ".." {
			return "", errEmptySegment
		}

		b.WriteByte('/')
		b.WriteString(url.PathEscape(s))
	}

	return b.String(), nil
}

// apiClient runs tool calls against the REST handlers in-process.
type apiClient struct {
	mux http.Handler
}

// get serves a GET for path and query as the user authenticated in ctx and
// turns the response into a tool result: the body as text on success, or an
// error result carrying the handler's (client-safe) error message and status
// otherwise, so the agent can see why and correct its arguments.
func (c *apiClient) get(ctx context.Context, path string, query url.Values) (*mcp.CallToolResult, error) {
	// Fail closed: without a user the handlers would treat the call as
	// anonymous, which isn't what any MCP caller is entitled to.
	if auth.UsernameFromContext(ctx) == "" {
		return nil, errors.New("not authenticated")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req.URL.RawQuery = query.Encode()

	resp, err := c.serve(req)
	if err != nil {
		return nil, err
	}

	if resp.overflow {
		return nil, fmt.Errorf("result exceeds %d bytes; narrow the query (e.g. with filters or a bounding box)", maxResultBytes)
	}

	text := resp.body.String()
	if resp.status < http.StatusOK || resp.status >= http.StatusMultipleChoices {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("%s (HTTP %d)", strings.TrimSpace(text), resp.status)}},
		}, nil
	}

	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
}

// serve runs req through the mux. Unlike a request served by net/http, a
// tool call doesn't run under the server's per-connection panic recovery, so
// a panicking handler is recovered here instead of taking the process down.
func (c *apiClient) serve(req *http.Request) (resp *responseBuffer, err error) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("mcp: panic serving %s: %v", req.URL.Path, p)

			resp, err = nil, errors.New("internal error")
		}
	}()

	resp = &responseBuffer{header: http.Header{}, limit: maxResultBytes}
	c.mux.ServeHTTP(resp, req)

	if resp.status == 0 {
		resp.status = http.StatusOK
	}

	return resp, nil
}

// responseBuffer is a minimal http.ResponseWriter that keeps a response in
// memory, up to limit body bytes.
type responseBuffer struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	limit    int
	overflow bool
}

// errResponseTooLarge is what a handler's Write sees once the body exceeds
// responseBuffer.limit.
var errResponseTooLarge = errors.New("response too large")

func (b *responseBuffer) Header() http.Header { return b.header }

func (b *responseBuffer) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *responseBuffer) Write(p []byte) (int, error) {
	b.WriteHeader(http.StatusOK)

	if b.overflow || b.body.Len()+len(p) > b.limit {
		b.overflow = true
		return 0, errResponseTooLarge
	}

	return b.body.Write(p)
}
