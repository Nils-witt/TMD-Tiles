package auditlog

import (
	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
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

	members []string
}

func (c Change) event() domain.Event {
	return domain.Event{
		Type:     domain.TypeChange,
		Entity:   c.entity,
		Action:   c.action,
		ID:       c.id,
		MapID:    c.mapID,
		Version:  c.version,
		Username: c.username,
		GroupID:  c.groupID,
		Members:  c.members,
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

	return Change{entity: domain.EntityMap, action: action, entityID: id, detail: detail, id: id, mapID: id}
}

// MapOwner is the transfer of map mapID to owner.
func MapOwner(action string, mapID uuid.UUID, owner string) Change {
	id := mapID.String()

	return Change{entity: domain.EntityMapOwner, action: action, entityID: id, detail: "owner=" + owner, id: id, mapID: id}
}

// MapVersion is a change to version of map mapID.
func MapVersion(action string, mapID uuid.UUID, version string) Change {
	m := mapID.String()

	return Change{entity: domain.EntityMapVersion, action: action, entityID: m + ":" + version, id: version, mapID: m, version: version}
}

// MapLayer is a change to the GeoJSON layer name of version of map mapID.
func MapLayer(action string, mapID uuid.UUID, version, name, detail string) Change {
	return versionChild(domain.EntityMapVersionLayer, action, mapID, version, name, detail)
}

// GeoObjectGroup is a change to the geo object group name of version of map
// mapID.
func GeoObjectGroup(action string, mapID uuid.UUID, version, name, detail string) Change {
	return versionChild(domain.EntityGeoObjectGroup, action, mapID, version, name, detail)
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

	return Change{entity: domain.EntityMapAlias, action: action, entityID: m + ":" + alias, detail: detail, id: alias, mapID: m}
}

// MapPermission is a change to username's grant on map mapID. Its event reaches
// username even once they can't see the map, so they hear of a revocation.
func MapPermission(action string, mapID uuid.UUID, username, detail string) Change {
	m := mapID.String()

	return Change{
		entity: domain.EntityMapPermission, action: action, entityID: m + ":" + username, detail: detail,
		id: username, mapID: m, username: username,
	}
}

// GroupMapPermission is a change to group groupID's grant on map mapID. Its
// event reaches the group's members, like MapPermission's.
func GroupMapPermission(action string, mapID, groupID uuid.UUID, detail string) Change {
	m, g := mapID.String(), groupID.String()

	return Change{
		entity: domain.EntityGroupMapPermission, action: action, entityID: m + ":" + g, detail: detail,
		id: g, mapID: m, groupID: g,
	}
}

// User is a change to the account username. Its event reaches username, whose
// own permissions it may change, besides admins.
func User(action, username, detail string) Change {
	return Change{entity: domain.EntityUser, action: action, entityID: username, detail: detail, id: username, username: username}
}

// Group is a change to group groupID. Its event reaches the group's members
// besides admins. A deleted group has none left, so its deletion names its
// former members.
func Group(action string, groupID uuid.UUID, formerMembers []string, detail string) Change {
	id := groupID.String()

	return Change{entity: domain.EntityGroup, action: action, entityID: id, detail: detail, id: id, groupID: id, members: formerMembers}
}

// GeoObject is a change to geo object objectID of version of map mapID.
func GeoObject(action string, mapID uuid.UUID, version string, objectID uuid.UUID, detail string) Change {
	m, id := mapID.String(), objectID.String()

	return Change{
		entity: domain.EntityGeoObject, action: action, entityID: id, detail: withDetail("map="+m+" version="+version, detail),
		id: id, mapID: m, version: version,
	}
}

// MCPToken is a change to the MCP token tokenID (tmd-kit's) of the user owner.
// Its event reaches the owner.
func MCPToken(action, tokenID, owner, detail string) Change {
	return Change{
		entity: domain.EntityMCPToken, action: action, entityID: tokenID, detail: withDetail("owner="+owner, detail),
		id: tokenID, username: owner,
	}
}

// APIToken is a change to the API token tokenID (tmd-kit's) of the user owner.
// Its event reaches the owner.
func APIToken(action, tokenID, owner, detail string) Change {
	return Change{
		entity: domain.EntityAPIToken, action: action, entityID: tokenID, detail: withDetail("owner="+owner, detail),
		id: tokenID, username: owner,
	}
}

// Admin is a change only admins hear of: an API key, API key scope or sync
// remote.
func Admin(entity, action, id, detail string) Change {
	return Change{entity: entity, action: action, entityID: id, detail: detail, id: id}
}
