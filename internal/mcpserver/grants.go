package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/store"
)

// errNotAuthenticated is returned for a tool call without an MCP token in
// its context, which auth.MCPTokenMiddleware rules out on /mcp itself.
var errNotAuthenticated = errors.New("not authenticated")

// requirement is one grant (see store.MCPTokenGrants) a tool needs from the
// calling MCP token.
type requirement struct {
	// name is how an error result names the grant to the agent.
	name    string
	granted func(store.MCPTokenGrants) bool
}

// The requirements tools are registered with. Read relies on the store
// having set it wherever write or delete is (see store.MCPTokenAccess).
var (
	needMapsRead         = requirement{"read access to maps", func(g store.MCPTokenGrants) bool { return g.Maps.Read }}
	needMapsWrite        = requirement{"write access to maps", func(g store.MCPTokenGrants) bool { return g.Maps.Write }}
	needMapsDelete       = requirement{"delete access to maps", func(g store.MCPTokenGrants) bool { return g.Maps.Delete }}
	needLayersRead       = requirement{"read access to layers", func(g store.MCPTokenGrants) bool { return g.Layers.Read }}
	needLayersWrite      = requirement{"write access to layers", func(g store.MCPTokenGrants) bool { return g.Layers.Write }}
	needLayersDelete     = requirement{"delete access to layers", func(g store.MCPTokenGrants) bool { return g.Layers.Delete }}
	needGeoObjectsRead   = requirement{"read access to geo objects", func(g store.MCPTokenGrants) bool { return g.GeoObjects.Read }}
	needGeoObjectsWrite  = requirement{"write access to geo objects", func(g store.MCPTokenGrants) bool { return g.GeoObjects.Write }}
	needGeoObjectsDelete = requirement{"delete access to geo objects", func(g store.MCPTokenGrants) bool { return g.GeoObjects.Delete }}
	needCreateMaps       = requirement{"permission to create maps", func(g store.MCPTokenGrants) bool { return g.CreateMaps }}
)

// checkGrants returns an error naming the first of needs that the MCP token
// in ctx lacks, or errNotAuthenticated if ctx carries none. Which maps the
// token reaches is checked by the REST handlers themselves (see
// access.Policy.ScopeAllowsMap), since only they know which map a request
// addresses once it is resolved.
func checkGrants(ctx context.Context, needs []requirement) error {
	token, ok := auth.MCPTokenFromContext(ctx)
	if !ok {
		return errNotAuthenticated
	}

	for _, need := range needs {
		if !need.granted(token.Grants) {
			return fmt.Errorf("this MCP token lacks %s; its grants are fixed when it is created", need.name)
		}
	}

	return nil
}
