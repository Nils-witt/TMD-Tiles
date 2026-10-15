// Package events fans entity-change notices out to connected WebSocket
// clients. It deliberately has no dependency on the store or webserver
// packages so both can publish to it without an import cycle.
package events

// Message types sent over the wire.
const (
	// TypeChange announces that one entity changed.
	TypeChange = "change"
	// TypeResync tells a client it may have missed events (its buffer
	// overflowed) and should refetch everything it displays.
	TypeResync = "resync"
)

// Entity names, matching the entityType vocabulary of the audit log.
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
	EntitySyncRemote         = "sync_remote"
	EntityAuditLog           = "audit_log"
)

// Actions, matching the audit log's plus ActionSync for changes mirrored in
// by the sync worker.
const (
	ActionCreate = "create"
	ActionDelete = "delete"
	ActionSync   = "sync"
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

	// Username and GroupID name the user or group a permission change
	// targets. They only steer delivery (see the WebSocket handler's filter)
	// and are never sent to clients.
	Username string `json:"-"`
	GroupID  string `json:"-"`
}

// Publisher accepts change notices. Publish must never block the caller.
type Publisher interface {
	Publish(Event)
}
