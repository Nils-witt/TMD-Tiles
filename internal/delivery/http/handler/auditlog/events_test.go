package auditlog

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

const (
	actionUpdate = "update"
	actionDelete = "delete"
	actionGrant  = "grant"
	actionCreate = "create"
	actionRevoke = "revoke"

	testUser = "bob"

	testMapID   = "11111111-1111-1111-1111-111111111111"
	testGroupID = "22222222-2222-2222-2222-222222222222"
	testObjID   = "33333333-3333-3333-3333-333333333333"
)

type changeCase struct {
	name     string
	change   Change
	entityID string
	detail   string
	event    domain.Event // Type is filled in by the tests
}

func changeCases() []changeCase {
	mapID, groupID, objID := uuid.MustParse(testMapID), uuid.MustParse(testGroupID), uuid.MustParse(testObjID)

	return []changeCase{
		{
			"map", Map(actionUpdate, mapID, `name="a b" visibleToAll=true`), testMapID, `name="a b" visibleToAll=true`,
			domain.Event{Entity: "map", Action: actionUpdate, ID: testMapID, MapID: testMapID},
		},
		{
			"map owner", MapOwner(actionUpdate, mapID, testUser), testMapID, "owner=" + testUser,
			domain.Event{Entity: "map_owner", Action: actionUpdate, ID: testMapID, MapID: testMapID},
		},
		{
			"map version upload", MapVersion("upload", mapID, "7"), testMapID + ":7", "",
			domain.Event{Entity: "map_version", Action: "upload", ID: "7", MapID: testMapID, Version: "7"},
		},
		{
			"map version layer", MapLayer(actionDelete, mapID, "7", "roads", ""), testMapID + ":7:roads", "",
			domain.Event{Entity: "map_version_layer", Action: actionDelete, ID: "roads", MapID: testMapID, Version: "7"},
		},
		{
			"map version layer color", MapLayer(actionUpdate, mapID, "7", "roads", "color"), testMapID + ":7:roads", "color",
			domain.Event{Entity: "map_version_layer", Action: actionUpdate, ID: "roads", MapID: testMapID, Version: "7"},
		},
		{
			"geo object group", GeoObjectGroup(actionDelete, mapID, "7", "residential", ""), testMapID + ":7:residential", "",
			domain.Event{Entity: "geo_object_group", Action: actionDelete, ID: "residential", MapID: testMapID, Version: "7"},
		},
		{
			"map alias", MapAlias(actionUpdate, mapID, "stable", "version=7"), testMapID + ":stable", "version=7",
			domain.Event{Entity: "map_alias", Action: actionUpdate, ID: "stable", MapID: testMapID},
		},
		{
			"map permission targets the user", MapPermission(actionGrant, mapID, "alice", "canView=true"), testMapID + ":alice", "canView=true",
			domain.Event{Entity: "map_permission", Action: actionGrant, ID: "alice", MapID: testMapID, Username: "alice"},
		},
		{
			"group map permission targets the group", GroupMapPermission(actionRevoke, mapID, groupID, ""), testMapID + ":" + testGroupID, "",
			domain.Event{Entity: "group_map_permission", Action: actionRevoke, ID: testGroupID, MapID: testMapID, GroupID: testGroupID},
		},
		{
			"geo object create", GeoObject(actionCreate, mapID, "7", objID, `name="x"`), testObjID, `map=` + testMapID + ` version=7 name="x"`,
			domain.Event{Entity: "geo_object", Action: actionCreate, ID: testObjID, MapID: testMapID, Version: "7"},
		},
		{
			"geo object delete", GeoObject(actionDelete, mapID, "7", objID, ""), testObjID, "map=" + testMapID + " version=7",
			domain.Event{Entity: "geo_object", Action: actionDelete, ID: testObjID, MapID: testMapID, Version: "7"},
		},
		{
			"geo object name can't spoof the map", GeoObject(actionUpdate, mapID, "7", objID, `name="x map=evil version=9"`),
			testObjID, `map=` + testMapID + ` version=7 name="x map=evil version=9"`,
			domain.Event{Entity: "geo_object", Action: actionUpdate, ID: testObjID, MapID: testMapID, Version: "7"},
		},
		{
			"mcp token targets its owner", MCPToken(actionCreate, testObjID, testUser, `name="owner=evil"`), testObjID, "owner=" + testUser + ` name="owner=evil"`,
			domain.Event{Entity: "mcp_token", Action: actionCreate, ID: testObjID, Username: testUser},
		},
		{
			"mcp token revoke", MCPToken(actionRevoke, testObjID, testUser, ""), testObjID, "owner=" + testUser,
			domain.Event{Entity: "mcp_token", Action: actionRevoke, ID: testObjID, Username: testUser},
		},
		{
			"api token targets its owner", APIToken(actionCreate, testObjID, testUser, `name="owner=evil"`), testObjID, "owner=" + testUser + ` name="owner=evil"`,
			domain.Event{Entity: "api_token", Action: actionCreate, ID: testObjID, Username: testUser},
		},
		{
			"api token revoke", APIToken(actionRevoke, testObjID, testUser, ""), testObjID, "owner=" + testUser,
			domain.Event{Entity: "api_token", Action: actionRevoke, ID: testObjID, Username: testUser},
		},
		{
			"user reaches its account", User(actionDelete, testUser, ""), testUser, "",
			domain.Event{Entity: "user", Action: actionDelete, ID: testUser, Username: testUser},
		},
		{
			"group reaches its members", Group(actionCreate, uuid.MustParse(testGroupID), nil, "name=g isAdmin=false"), testGroupID, "name=g isAdmin=false",
			domain.Event{Entity: "group", Action: actionCreate, ID: testGroupID, GroupID: testGroupID},
		},
		{
			"deleted group reaches its former members", Group(actionDelete, uuid.MustParse(testGroupID), []string{testUser}, ""), testGroupID, "",
			domain.Event{Entity: "group", Action: actionDelete, ID: testGroupID, GroupID: testGroupID, Members: []string{testUser}},
		},
		{
			"api key scope stays admin-scoped", Admin(domain.EntityAPIKeyScope, actionGrant, testGroupID+":"+testMapID, "owner="+testUser+" versions=[]"),
			testGroupID + ":" + testMapID, "owner=" + testUser + " versions=[]",
			domain.Event{Entity: "api_key_scope", Action: actionGrant, ID: testGroupID + ":" + testMapID},
		},
		{
			"sync remote", Admin(domain.EntitySyncRemote, "trigger", testGroupID, ""), testGroupID, "",
			domain.Event{Entity: "sync_remote", Action: "trigger", ID: testGroupID},
		},
	}
}

func TestChange(t *testing.T) {
	t.Parallel()

	for _, tt := range changeCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := tt.change

			if c.entity != tt.event.Entity || c.action != tt.event.Action || c.entityID != tt.entityID || c.detail != tt.detail {
				t.Errorf("audit entry = (%s, %s, %q, %q), want (%s, %s, %q, %q)",
					c.entity, c.action, c.entityID, c.detail, tt.event.Entity, tt.event.Action, tt.entityID, tt.detail)
			}

			want := tt.event
			want.Type = domain.TypeChange

			if got := c.event(); !reflect.DeepEqual(got, want) {
				t.Errorf("event() = %+v, want %+v", got, want)
			}
		})
	}
}
