package auditlog

import (
	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/events"
)

// Change is one mutation that has just succeeded, described once for both
// of its records: the audit log entry, whose entityId packs the ids of the
// entity and its parents into one string, and the realtime event, which
// carries them as separate fields so the WebSocket filter can tell who may
// hear of it. Building both from the same fields means they can't drift
// apart. Make one with the constructor for its entity, and pass it to
// Record.
type Change struct {
	entity, action, entityID, detail string

	// The event's fields; id is the entity's own id, without its parents'.
	id, mapID, version, username, groupID string
}

// event is the change notice c publishes.
func (c Change) event() events.Event {
	return events.Event{
		Type:     events.TypeChange,
		Entity:   c.entity,
		Action:   c.action,
		ID:       c.id,
		MapID:    c.mapID,
		Version:  c.version,
		Username: c.username,
		GroupID:  c.groupID,
	}
}

// withDetail returns detail prefixed by the fixed leading words of an audit
// detail, which identify the entity's context ("map=... version=...",
// "owner=..."), separated by a space if detail isn't empty.
func withDetail(prefix, detail string) string {
	if detail == "" {
		return prefix
	}

	return prefix + " " + detail
}

// Map is a change to map mapID itself, such as creating, updating, copying
// or deleting it.
func Map(action string, mapID uuid.UUID, detail string) Change {
	id := mapID.String()

	return Change{entity: events.EntityMap, action: action, entityID: id, detail: detail, id: id, mapID: id}
}

// MapOwner is the transfer of map mapID to owner.
func MapOwner(action string, mapID uuid.UUID, owner string) Change {
	id := mapID.String()

	return Change{entity: events.EntityMapOwner, action: action, entityID: id, detail: "owner=" + owner, id: id, mapID: id}
}

// MapVersion is a change to version of map mapID, such as uploading or
// deleting it.
func MapVersion(action string, mapID uuid.UUID, version string) Change {
	m := mapID.String()

	return Change{entity: events.EntityMapVersion, action: action, entityID: m + ":" + version, id: version, mapID: m, version: version}
}

// MapLayer is a change to the GeoJSON layer name of version of map mapID.
func MapLayer(action string, mapID uuid.UUID, version, name, detail string) Change {
	return versionChild(events.EntityMapVersionLayer, action, mapID, version, name, detail)
}

// GeoObjectGroup is a change to the geo object group name of version of map
// mapID.
func GeoObjectGroup(action string, mapID uuid.UUID, version, name, detail string) Change {
	return versionChild(events.EntityGeoObjectGroup, action, mapID, version, name, detail)
}

// versionChild is a change to something identified by name within version
// of map mapID.
func versionChild(entity, action string, mapID uuid.UUID, version, name, detail string) Change {
	m := mapID.String()

	return Change{
		entity: entity, action: action, entityID: m + ":" + version + ":" + name, detail: detail,
		id: name, mapID: m, version: version,
	}
}

// MapAlias is a change to the version alias of map mapID.
func MapAlias(action string, mapID uuid.UUID, alias, detail string) Change {
	m := mapID.String()

	return Change{entity: events.EntityMapAlias, action: action, entityID: m + ":" + alias, detail: detail, id: alias, mapID: m}
}

// MapPermission is a change to username's grant on map mapID. Its event
// reaches username even once they can no longer see the map, so they hear
// of a revocation.
func MapPermission(action string, mapID uuid.UUID, username, detail string) Change {
	m := mapID.String()

	return Change{
		entity: events.EntityMapPermission, action: action, entityID: m + ":" + username, detail: detail,
		id: username, mapID: m, username: username,
	}
}

// GroupMapPermission is a change to group groupID's grant on map mapID. Its
// event reaches the group's members, like MapPermission's.
func GroupMapPermission(action string, mapID, groupID uuid.UUID, detail string) Change {
	m, g := mapID.String(), groupID.String()

	return Change{
		entity: events.EntityGroupMapPermission, action: action, entityID: m + ":" + g, detail: detail,
		id: g, mapID: m, groupID: g,
	}
}

// GeoObject is a change to geo object objectID of version of map mapID. Its
// detail starts with "map=<mapID> version=<version>", followed by detail.
func GeoObject(action string, mapID uuid.UUID, version string, objectID uuid.UUID, detail string) Change {
	m, id := mapID.String(), objectID.String()

	return Change{
		entity: events.EntityGeoObject, action: action, entityID: id, detail: withDetail("map="+m+" version="+version, detail),
		id: id, mapID: m, version: version,
	}
}

// MCPToken is a change to MCP token tokenID of owner. Its detail starts with
// "owner=<owner>", followed by detail, and its event reaches the owner, who
// manages their own tokens.
func MCPToken(action string, tokenID uuid.UUID, owner, detail string) Change {
	id := tokenID.String()

	return Change{
		entity: events.EntityMCPToken, action: action, entityID: id, detail: withDetail("owner="+owner, detail),
		id: id, username: owner,
	}
}

// Admin is a change to an entity only admins hear of: a user, group, API
// key, API key scope or sync remote, identified by id.
func Admin(entity, action, id, detail string) Change {
	return Change{entity: entity, action: action, entityID: id, detail: detail, id: id}
}
