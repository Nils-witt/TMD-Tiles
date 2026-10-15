package auditlog

import (
	"strings"

	"nilswitt.dev/tileserve-go/internal/events"
)

// eventFromAudit turns the arguments of one RecordAudit call into the change
// notice published alongside it. It relies on the composite entity ids the
// handlers already build (see the RecordAudit call sites) and, for geo
// objects, on the fixed "map=<id> version=<v> ..." prefix of their detail;
// the events_test.go table covers every entityType so a format drift there
// fails loudly instead of silently dropping notifications.
func eventFromAudit(action, entityType, entityID, detail string) events.Event {
	ev := events.Event{Type: events.TypeChange, Entity: entityType, Action: action, ID: entityID}

	switch entityType {
	case events.EntityMap, events.EntityMapOwner:
		ev.MapID = entityID
	case events.EntityMapVersion:
		ev.MapID, ev.Version = cut(entityID)
		ev.ID = ev.Version
	case events.EntityMapVersionLayer, events.EntityGeoObjectGroup:
		parts := strings.SplitN(entityID, ":", 3)
		if len(parts) == 3 {
			ev.MapID, ev.Version, ev.ID = parts[0], parts[1], parts[2]
		}
	case events.EntityMapAlias:
		ev.MapID, ev.ID = cut(entityID)
	case events.EntityMapPermission:
		ev.MapID, ev.Username = cut(entityID)
		ev.ID = ev.Username
	case events.EntityGroupMapPermission:
		ev.MapID, ev.GroupID = cut(entityID)
		ev.ID = ev.GroupID
	case events.EntityGeoObject:
		ev.MapID = detailField(detail, "map")
		ev.Version = detailField(detail, "version")
	case events.EntityMCPToken:
		// The owner manages their own tokens, so they must hear of changes.
		ev.Username = detailField(detail, "owner")
	}

	return ev
}

// cut splits a "first:rest" composite id; a value with no colon is all first.
func cut(id string) (first, rest string) {
	first, rest, _ = strings.Cut(id, ":")

	return first, rest
}

// detailField returns the value of the first "key=value" word of detail, or
// "". Only the leading, handler-controlled words are ever asked for: later
// words can carry user-supplied (quoted) text, which is why the first match
// wins.
func detailField(detail, key string) string {
	for word := range strings.FieldsSeq(detail) {
		if v, ok := strings.CutPrefix(word, key+"="); ok {
			return v
		}
	}

	return ""
}
