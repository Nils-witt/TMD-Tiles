package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/store"
)

// errNotAuthenticated can't happen on /mcp itself, since
// auth.MCPTokenMiddleware rules it out.
var errNotAuthenticated = errors.New("not authenticated")

type requirement struct {
	name    string
	granted func(store.MCPTokenGrants) bool
}

// Read relies on the store having set it wherever write or delete is (see
// store.MCPTokenAccess).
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

// checkGrants leaves map reach to the REST handlers (see
// access.Policy.ScopeAllowsMap), since only they know which map a request
// addresses.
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
