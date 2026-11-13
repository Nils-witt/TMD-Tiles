// Package events fans entity-change notices out to WebSocket clients. It
// depends on neither store nor webserver, so both can publish without an import
// cycle.
package events

const (
	// TypeChange announces that one entity changed.
	TypeChange = "change"
	// TypeResync tells a client its buffer overflowed and it should refetch
	// everything it displays.
	TypeResync = "resync"
)

// Entity names match the audit log's entityType vocabulary.
const (
	EntityMap                = "map"
	EntityMapVersion         = "map_version"
	EntityMapVersionLayer    = "map_version_layer"
	EntityGeoObjectGroup     = "geo_object_group"
	EntityMapAlias           = "map_alias"
	EntityMapOwner           = "map_owner"
	EntityMapPermission      = "map_permission"
	EntityGroupMapPermission = "group_map_permission"
	EntityGeoObject          = "geo_object"
	EntityUser               = "user"
	EntityGroup              = "group"
	EntityAPIKey             = "api_key"
	EntityAPIKeyScope        = "api_key_scope" //nolint:gosec // G101: an entity name, not a credential
	EntityMCPToken           = "mcp_token"     //nolint:gosec // G101: an entity name, not a credential
	EntityAPIToken           = "api_token"
	EntitySyncRemote         = "sync_remote"
	EntityAuditLog           = "audit_log"
)

// Actions match the audit log's, plus ActionSync for changes mirrored in by the
// sync worker.
const (
	ActionCreate = "create"
	ActionDelete = "delete"
	ActionSync   = "sync"
	// ActionAddressSync announces a new outcome of a map's push to the
	// address server.
	ActionAddressSync = "address_sync"
)

// Event is one change notice. It carries identifiers only, never entity
// data: clients refetch through the permission-checked REST endpoints.
type Event struct {
	Type    string `json:"type"`
	Entity  string `json:"entity,omitempty"`
	Action  string `json:"action,omitempty"`
	ID      string `json:"id,omitempty"`
	MapID   string `json:"mapId,omitempty"`
	Version string `json:"version,omitempty"`

	// Username and GroupID name a permission change's target. They only steer
	// delivery and are never sent to clients.
	Username string `json:"-"`
	GroupID  string `json:"-"`
}

// Publisher accepts change notices. Publish must never block the caller.
type Publisher interface {
	Publish(Event)
}
