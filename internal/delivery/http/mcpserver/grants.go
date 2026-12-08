package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

// errNotAuthenticated can't happen on /mcp itself, since
// auth.MCPTokenMiddleware rules it out.
var errNotAuthenticated = errors.New("not authenticated")

type requirement struct {
	name    string
	granted func(domain.MCPGrants) bool
}

// Read relies on domain.MCPGrantsOf having set it wherever write or delete
// is.
var (
	needMapsRead         = requirement{"read access to maps", func(g domain.MCPGrants) bool { return g.Maps.Read }}
	needMapsWrite        = requirement{"write access to maps", func(g domain.MCPGrants) bool { return g.Maps.Write }}
	needMapsDelete       = requirement{"delete access to maps", func(g domain.MCPGrants) bool { return g.Maps.Delete }}
	needLayersRead       = requirement{"read access to layers", func(g domain.MCPGrants) bool { return g.Layers.Read }}
	needLayersWrite      = requirement{"write access to layers", func(g domain.MCPGrants) bool { return g.Layers.Write }}
	needLayersDelete     = requirement{"delete access to layers", func(g domain.MCPGrants) bool { return g.Layers.Delete }}
	needGeoObjectsRead   = requirement{"read access to geo objects", func(g domain.MCPGrants) bool { return g.GeoObjects.Read }}
	needGeoObjectsWrite  = requirement{"write access to geo objects", func(g domain.MCPGrants) bool { return g.GeoObjects.Write }}
	needGeoObjectsDelete = requirement{"delete access to geo objects", func(g domain.MCPGrants) bool { return g.GeoObjects.Delete }}
	needCreateMaps       = requirement{"permission to create maps", func(g domain.MCPGrants) bool { return g.CreateMaps }}
)

// checkGrants leaves map reach to the REST handlers (see
// access.Policy.ScopeAllowsMap), since only they know which map a request
// addresses.
func checkGrants(ctx context.Context, needs []requirement) error {
	token, ok := auth.MCPTokenFromContext(ctx)
	if !ok {
		return errNotAuthenticated
	}

	grants := domain.MCPGrantsOf(token.Scopes)

	for _, need := range needs {
		if !need.granted(grants) {
			return fmt.Errorf("this MCP token lacks %s; its scopes are fixed when it is created, and it only holds those its owner holds", need.name)
		}
	}

	return nil
}
