// Package domain holds the tile server's entities, their validation rules and
// the errors every layer shares, with the vocabularies of the change events
// (Event) and of the scopes an MCP token may be granted (MCPGrants). It
// imports no other package of the module, so the use cases, the adapters in
// infrastructure and the HTTP delivery can all depend on it.
//
// The entities carry db tags as well as json tags: the PostgreSQL repository
// scans rows straight into them (pgx.RowToStructByName), and the REST API and
// the sync between tile servers encode them as they are.
package domain
