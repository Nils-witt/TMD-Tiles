// Package mcpserver exposes a Model Context Protocol server for AI agents to
// work with maps, versions, aliases, layers and geo objects.
//
// Every tool is a thin adapter that runs an in-process request against an
// existing REST handler with the MCP request's authenticated context, so
// authorization lives only in package webserver and can't drift between REST
// and MCP. This package only adds the check that the MCP token holds the read,
// write, delete or create grant the tool needs (see requirement).
package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/version"
)

const (
	// maxRequestBodyBytes caps an MCP request body, which also limits
	// put_layer's GeoJSON to roughly this size, against maxLayerSize over REST.
	maxRequestBodyBytes = 1 << 20

	// maxResultBytes caps a tool's result. A larger one is refused with a hint
	// to narrow the query instead of being truncated into invalid JSON.
	maxResultBytes = 2 << 20

	instructions = "tileserve-go hosts maps made of versioned tile pyramids, " +
		"each version carrying GeoJSON layers and geo objects (named points " +
		"with an address). Start with list_maps to find a map's id, then use " +
		"its id with the other tools. A version is a number, an alias (see " +
		"list_map_aliases) or \"current\" (the default). Tools act as the " +
		"token's owner, limited to what the token was granted when it was " +
		"created: read, write and delete access per area (maps, layers, geo " +
		"objects), creating maps, and which maps it reaches. A call outside " +
		"those grants fails with an error naming the missing grant; grants " +
		"can't be changed, so more access needs a new token."
)

// errEmptySegment is returned for a map id, version, layer name or object id
// that can't stand as one URL path segment.
var errEmptySegment = errors.New(`ids, versions and names must not be empty, "." or ".."`)

// Handlers are the REST handlers the tools delegate to, without auth
// middleware, served at the same patterns as their public routes. A nil field
// panics in NewHandler.
type Handlers struct {
	ListMaps    http.Handler // GET /maps
	CreateMap   http.Handler // POST /maps
	GetMap      http.Handler // GET /maps/{id}
	UpdateMap   http.Handler // PUT /maps/{id}
	DeleteMap   http.Handler // DELETE /maps/{id}
	CopyMap     http.Handler // POST /maps/{id}/copy
	GetMapOwner http.Handler // GET /maps/{id}/owner
	SetMapOwner http.Handler // PUT /maps/{id}/owner

	ListMapVersions     http.Handler // GET /maps/{id}/versions
	GetMapVersionBounds http.Handler // GET /maps/{id}/version/{version}/bounds
	// DeleteMapVersion is admin-only on the REST API, where that is checked
	// at registration rather than in the handler; the caller must wrap it
	// in the same check.
	DeleteMapVersion http.Handler // DELETE /maps/{id}/version/{version}

	ListMapAliases http.Handler // GET /maps/{id}/aliases
	GetMapAlias    http.Handler // GET /maps/{id}/aliases/{alias}
	SetMapAlias    http.Handler // PUT /maps/{id}/aliases/{alias}
	DeleteMapAlias http.Handler // DELETE /maps/{id}/aliases/{alias}

	ListLayers    http.Handler // GET /maps/{id}/version/{version}/layers
	GetLayer      http.Handler // GET /maps/{id}/version/{version}/layers/{name}
	PutLayer      http.Handler // PUT /maps/{id}/version/{version}/layers/{name}
	SetLayerColor http.Handler // PUT /maps/{id}/version/{version}/layers/{name}/color
	DeleteLayer   http.Handler // DELETE /maps/{id}/version/{version}/layers/{name}

	ListGeoObjects  http.Handler // GET /maps/{id}/version/{version}/geo-objects
	CreateGeoObject http.Handler // POST /maps/{id}/version/{version}/geo-objects
	GetGeoObject    http.Handler // GET /maps/{id}/version/{version}/geo-objects/{objectId}
	UpdateGeoObject http.Handler // PUT /maps/{id}/version/{version}/geo-objects/{objectId}
	DeleteGeoObject http.Handler // DELETE /maps/{id}/version/{version}/geo-objects/{objectId}

	ListGeoObjectGroups    http.Handler // GET /maps/{id}/version/{version}/geo-object-groups
	PutGeoObjectGroup      http.Handler // PUT /maps/{id}/version/{version}/geo-object-groups/{name}
	SetGeoObjectGroupColor http.Handler // PUT /maps/{id}/version/{version}/geo-object-groups/{name}/color
	DeleteGeoObjectGroup   http.Handler // DELETE /maps/{id}/version/{version}/geo-object-groups/{name}
}

// NewHandler returns the MCP server's Streamable HTTP endpoint, which must be
// wrapped in auth.MCPTokenMiddleware.
//
// The server is stateless (no Mcp-Session-Id): that is what lets tools see the
// request's token, and a session can't outlive its token or be picked up by
// another user.
//
// Localhost DNS-rebinding protection is off: it would reject every request from
// a reverse proxy on the same host, and a rebinding page can't attach the
// bearer token this endpoint requires anyway.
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

// serverVersion is the release tag, or the commit for an untagged build.
func serverVersion() string {
	if version.Version != "" {
		return version.Version
	}

	return "dev-" + version.Commit
}

// newAPIMux uses the public routes' patterns so the handlers' r.PathValue calls
// work unchanged.
func newAPIMux(h Handlers) *http.ServeMux {
	const (
		mapPath     = "/maps/{id}"
		versionPath = mapPath + "/version/{version}"
	)

	mux := http.NewServeMux()
	routes := []struct {
		pattern string
		handler http.Handler
	}{
		{"GET /maps", h.ListMaps},
		{"POST /maps", h.CreateMap},
		{"GET " + mapPath, h.GetMap},
		{"PUT " + mapPath, h.UpdateMap},
		{"DELETE " + mapPath, h.DeleteMap},
		{"POST " + mapPath + "/copy", h.CopyMap},
		{"GET " + mapPath + "/owner", h.GetMapOwner},
		{"PUT " + mapPath + "/owner", h.SetMapOwner},
		{"GET " + mapPath + "/versions", h.ListMapVersions},
		{"GET " + versionPath + "/bounds", h.GetMapVersionBounds},
		{"DELETE " + versionPath, h.DeleteMapVersion},
		{"GET " + mapPath + "/aliases", h.ListMapAliases},
		{"GET " + mapPath + "/aliases/{alias}", h.GetMapAlias},
		{"PUT " + mapPath + "/aliases/{alias}", h.SetMapAlias},
		{"DELETE " + mapPath + "/aliases/{alias}", h.DeleteMapAlias},
		{"GET " + versionPath + "/layers", h.ListLayers},
		{"GET " + versionPath + "/layers/{name}", h.GetLayer},
		{"PUT " + versionPath + "/layers/{name}", h.PutLayer},
		{"PUT " + versionPath + "/layers/{name}/color", h.SetLayerColor},
		{"DELETE " + versionPath + "/layers/{name}", h.DeleteLayer},
		{"GET " + versionPath + "/geo-objects", h.ListGeoObjects},
		{"POST " + versionPath + "/geo-objects", h.CreateGeoObject},
		{"GET " + versionPath + "/geo-objects/{objectId}", h.GetGeoObject},
		{"PUT " + versionPath + "/geo-objects/{objectId}", h.UpdateGeoObject},
		{"DELETE " + versionPath + "/geo-objects/{objectId}", h.DeleteGeoObject},
		{"GET " + versionPath + "/geo-object-groups", h.ListGeoObjectGroups},
		{"PUT " + versionPath + "/geo-object-groups/{name}", h.PutGeoObjectGroup},
		{"PUT " + versionPath + "/geo-object-groups/{name}/color", h.SetGeoObjectGroupColor},
		{"DELETE " + versionPath + "/geo-object-groups/{name}", h.DeleteGeoObjectGroup},
	}

	for _, r := range routes {
		mux.Handle(r.pattern, r.handler)
	}

	return mux
}

// apiPath escapes each segment so a "/" or "?" in a tool argument can't reach
// another route. "." and ".." are refused, since ServeMux would redirect the
// cleaned path.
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

type apiRequest struct {
	method      string
	path        string
	query       url.Values
	body        []byte
	contentType string
}

type apiClient struct {
	mux http.Handler
}

// do returns an error result carrying the handler's status and message, so the
// agent can correct its arguments.
func (c *apiClient) do(ctx context.Context, req apiRequest) (*mcp.CallToolResult, error) {
	// Fail closed: without a user the handlers would treat the call as
	// anonymous, which isn't what any MCP caller is entitled to.
	if auth.UsernameFromContext(ctx) == "" {
		return nil, errNotAuthenticated
	}

	var body io.Reader = http.NoBody
	if req.body != nil {
		body = bytes.NewReader(req.body)
	}

	httpReq, err := http.NewRequestWithContext(ctx, req.method, req.path, body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	httpReq.URL.RawQuery = req.query.Encode()
	if req.body != nil {
		httpReq.Header.Set("Content-Type", req.contentType)
	}

	resp, err := c.serve(httpReq)
	if err != nil {
		return nil, err
	}

	if resp.overflow {
		return nil, fmt.Errorf("result exceeds %d bytes; narrow the query (e.g. with filters or a bounding box)", maxResultBytes)
	}

	text := strings.TrimSpace(resp.body.String())
	if resp.status < http.StatusOK || resp.status >= http.StatusMultipleChoices {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("%s (HTTP %d)", text, resp.status)}},
		}, nil
	}

	if text == "" {
		text = fmt.Sprintf("OK (HTTP %d)", resp.status)
	}

	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
}

// serve recovers panics itself, since a tool call doesn't run under net/http's
// per-connection recovery.
func (c *apiClient) serve(req *http.Request) (resp *responseBuffer, err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("mcp tool request panicked", "method", req.Method, "path", req.URL.Path, "panic", p)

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

type responseBuffer struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	limit    int
	overflow bool
}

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
