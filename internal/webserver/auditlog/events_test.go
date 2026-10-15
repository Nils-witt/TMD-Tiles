package auditlog

import (
	"testing"

	"nilswitt.dev/tileserve-go/internal/events"
)

func TestEventFromAudit(t *testing.T) {
	t.Parallel()

	const (
		actionUpdate = "update"
		actionDelete = "delete"
		actionGrant  = "grant"
		actionCreate = "create"

		entityGeoObject = "geo_object"

		mapID   = "11111111-1111-1111-1111-111111111111"
		groupID = "22222222-2222-2222-2222-222222222222"
		objID   = "33333333-3333-3333-3333-333333333333"
	)

	tests := []struct {
		name                                 string
		action, entityType, entityID, detail string
		want                                 events.Event
	}{
		{
			name: "map", action: actionUpdate, entityType: "map", entityID: mapID, detail: `name="a b" visibleToAll=true`,
			want: events.Event{Entity: "map", Action: actionUpdate, ID: mapID, MapID: mapID},
		},
		{
			name: "map owner", action: actionUpdate, entityType: "map_owner", entityID: mapID, detail: "owner=bob",
			want: events.Event{Entity: "map_owner", Action: actionUpdate, ID: mapID, MapID: mapID},
		},
		{
			name: "map version upload", action: "upload", entityType: "map_version", entityID: mapID + ":7",
			want: events.Event{Entity: "map_version", Action: "upload", ID: "7", MapID: mapID, Version: "7"},
		},
		{
			name: "map version layer", action: actionDelete, entityType: "map_version_layer", entityID: mapID + ":7:roads",
			want: events.Event{Entity: "map_version_layer", Action: actionDelete, ID: "roads", MapID: mapID, Version: "7"},
		},
		{
			name: "geo object group", action: actionDelete, entityType: "geo_object_group", entityID: mapID + ":7:residential",
			want: events.Event{Entity: "geo_object_group", Action: actionDelete, ID: "residential", MapID: mapID, Version: "7"},
		},
		{
			name: "map alias", action: actionUpdate, entityType: "map_alias", entityID: mapID + ":stable", detail: "version=7",
			want: events.Event{Entity: "map_alias", Action: actionUpdate, ID: "stable", MapID: mapID},
		},
		{
			name: "map permission targets the user", action: actionGrant, entityType: "map_permission", entityID: mapID + ":alice",
			want: events.Event{Entity: "map_permission", Action: actionGrant, ID: "alice", MapID: mapID, Username: "alice"},
		},
		{
			name: "group map permission targets the group", action: "revoke", entityType: "group_map_permission", entityID: mapID + ":" + groupID,
			want: events.Event{Entity: "group_map_permission", Action: "revoke", ID: groupID, MapID: mapID, GroupID: groupID},
		},
		{
			name: "geo object create", action: actionCreate, entityType: entityGeoObject, entityID: objID, detail: `map=` + mapID + ` version=7 name="x"`,
			want: events.Event{Entity: entityGeoObject, Action: actionCreate, ID: objID, MapID: mapID, Version: "7"},
		},
		{
			name: "geo object delete", action: actionDelete, entityType: entityGeoObject, entityID: objID, detail: "map=" + mapID + " version=7",
			want: events.Event{Entity: entityGeoObject, Action: actionDelete, ID: objID, MapID: mapID, Version: "7"},
		},
		{
			name: "geo object name can't spoof the map", action: actionUpdate, entityType: entityGeoObject, entityID: objID,
			detail: `map=` + mapID + ` version=7 name="x map=evil version=9"`,
			want:   events.Event{Entity: entityGeoObject, Action: actionUpdate, ID: objID, MapID: mapID, Version: "7"},
		},
		{
			name: "geo object with unparsable detail has no map", action: actionUpdate, entityType: entityGeoObject, entityID: objID, detail: "garbage",
			want: events.Event{Entity: entityGeoObject, Action: actionUpdate, ID: objID},
		},
		{
			name: "user", action: actionDelete, entityType: "user", entityID: "bob",
			want: events.Event{Entity: "user", Action: actionDelete, ID: "bob"},
		},
		{
			name: "group", action: actionCreate, entityType: "group", entityID: groupID,
			want: events.Event{Entity: "group", Action: actionCreate, ID: groupID},
		},
		{
			name: "api key scope stays admin-scoped", action: actionGrant, entityType: "api_key_scope", entityID: groupID + ":" + mapID,
			want: events.Event{Entity: "api_key_scope", Action: actionGrant, ID: groupID + ":" + mapID},
		},
		{
			name: "mcp token targets its owner", action: actionCreate, entityType: "mcp_token", entityID: objID, detail: `owner=bob name="owner=evil"`,
			want: events.Event{Entity: "mcp_token", Action: actionCreate, ID: objID, Username: "bob"},
		},
		{
			name: "sync remote", action: "trigger", entityType: "sync_remote", entityID: groupID,
			want: events.Event{Entity: "sync_remote", Action: "trigger", ID: groupID},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.want.Type = events.TypeChange

			if got := eventFromAudit(tt.action, tt.entityType, tt.entityID, tt.detail); got != tt.want {
				t.Errorf("eventFromAudit() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
