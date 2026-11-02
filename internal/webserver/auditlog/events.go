package auditlog

import (
	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/events"
)

// Change describes a successful mutation once for both its audit log entry,
// whose entityId packs the ids of the entity and its parents, and its realtime
// event, which carries them separately for the WebSocket filter. Building both
// from one value means they can't drift apart. Make one with the constructor
// for its entity.
type Change struct {
	entity, action, entityID, detail string

	// id is the entity's own id, without its parents'.
	id, mapID, version, username, groupID string
}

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

// withDetail joins prefix and detail with a space if detail isn't empty.
func withDetail(prefix, detail string) string {
	if detail == "" {
		return prefix
	}

	return prefix + " " + detail
}

// Map is a change to map mapID itself.
func Map(action string, mapID uuid.UUID, detail string) Change {
	id := mapID.String()

	return Change{entity: events.EntityMap, action: action, entityID: id, detail: detail, id: id, mapID: id}
}

// MapOwner is the transfer of map mapID to owner.
func MapOwner(action string, mapID uuid.UUID, owner string) Change {
	id := mapID.String()

	return Change{entity: events.EntityMapOwner, action: action, entityID: id, detail: "owner=" + owner, id: id, mapID: id}
}

// MapVersion is a change to version of map mapID.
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

// MapPermission is a change to username's grant on map mapID. Its event reaches
// username even once they can't see the map, so they hear of a revocation.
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

// GeoObject is a change to geo object objectID of version of map mapID.
func GeoObject(action string, mapID uuid.UUID, version string, objectID uuid.UUID, detail string) Change {
	m, id := mapID.String(), objectID.String()

	return Change{
		entity: events.EntityGeoObject, action: action, entityID: id, detail: withDetail("map="+m+" version="+version, detail),
		id: id, mapID: m, version: version,
	}
}

// MCPToken is a change to owner's MCP token tokenID. Its event reaches the
// owner.
func MCPToken(action string, tokenID uuid.UUID, owner, detail string) Change {
	id := tokenID.String()

	return Change{
		entity: events.EntityMCPToken, action: action, entityID: id, detail: withDetail("owner="+owner, detail),
		id: id, username: owner,
	}
}

// APIToken is a change to owner's API token tokenID. Its event reaches the
// owner.
func APIToken(action string, tokenID uuid.UUID, owner, detail string) Change {
	id := tokenID.String()

	return Change{
		entity: events.EntityAPIToken, action: action, entityID: id, detail: withDetail("owner="+owner, detail),
		id: id, username: owner,
	}
}

// Admin is a change only admins hear of: a user, group, API key, API key scope
// or sync remote.
func Admin(entity, action, id, detail string) Change {
	return Change{entity: entity, action: action, entityID: id, detail: detail, id: id}
}
