package access_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"
	"nilswitt.dev/tmd-tiles/internal/usecase/access/accesstest"
)

const (
	userAdmin   = "admin"       // global is_admin
	userEditor  = "editor"      // global can_edit
	userCreator = "creator"     // global can_create
	userViewAll = "viewall"     // global can_view_all
	userAllVers = "allversions" // global can_view_all_versions
	userAlice   = "alice"       // owns both maps, holds no global flag
	userGranted = "granted"     // per-map can_edit on mapPrivate
	userViewer  = "viewer"      // per-map can_view on mapPrivate
	userNobody  = "nobody"      // exists, holds nothing
	userGhost   = "ghost"       // doesn't exist, so its permission lookup fails
)

const (
	caseUnknownUser = "unknown user fails"
	caseLookupFails = "lookup fails"
)

var (
	mapPrivate = uuid.MustParse("00000000-0000-0000-0000-00000000a001") // current version 2
	mapPublic  = uuid.MustParse("00000000-0000-0000-0000-00000000a002") // visible to all, current version 1
	mapMissing = uuid.MustParse("00000000-0000-0000-0000-00000000a003") // doesn't exist
	keyScoped  = uuid.MustParse("00000000-0000-0000-0000-00000000b001") // mapPublic (all versions), mapPrivate (version 1)
	keyNoMaps  = uuid.MustParse("00000000-0000-0000-0000-00000000b002") // scoped to no map at all

	errDown = errors.New("database down")
)

func policy(failing bool) access.Policy {
	if failing {
		return access.New(&accesstest.Store{Err: errDown})
	}

	return access.New(&accesstest.Store{
		Maps: map[uuid.UUID]domain.MapRecord{
			mapPrivate: {UUID: mapPrivate, Owner: userAlice, CurrentVersion: "2"},
			mapPublic:  {UUID: mapPublic, Owner: userAlice, CurrentVersion: "1", VisibleToAll: true},
		},
		Permissions: map[string]domain.Permissions{
			userAdmin:   {IsAdmin: true},
			userEditor:  {CanEdit: true},
			userCreator: {CanCreate: true},
			userViewAll: {CanViewAll: true},
			userAllVers: {CanViewAllVersions: true},
			userAlice:   {},
			userGranted: {},
			userViewer:  {},
			userNobody:  {},
		},
		MapPermissions: map[accesstest.MapUser]domain.MapPermission{
			{MapID: mapPrivate, Username: userGranted}: {CanEdit: true},
			{MapID: mapPrivate, Username: userViewer}:  {CanView: true},
		},
		APIKeyScopes: map[uuid.UUID]map[uuid.UUID][]string{
			keyScoped: {mapPublic: nil, mapPrivate: {"1"}},
			keyNoMaps: {},
		},
	})
}

func user(username string) access.Principal {
	return access.Principal{Username: username}
}

func withKey(username string, key uuid.UUID) access.Principal {
	return access.Principal{Username: username, APIKeyID: uuid.NullUUID{UUID: key, Valid: true}}
}

func withToken(username string, grants domain.MCPGrants) access.Principal {
	return access.Principal{Username: username, MCPGrants: &grants}
}

func screenOf(username string, maps ...uuid.UUID) access.Principal {
	return access.Principal{Username: username, ScreenGrant: &domain.ScreenGrant{Maps: maps}}
}

func check(t *testing.T, got bool, err error, want, wantErr bool) {
	t.Helper()

	if got != want || (err != nil) != wantErr {
		t.Errorf("got %v, %v; want %v (error: %v)", got, err, want, wantErr)
	}
}

func TestPolicy_ScopeAllows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		p           access.Principal
		failing     bool
		mapID       uuid.UUID
		version     string
		wantMap     bool
		wantVersion bool
		wantErr     bool
	}{
		{"login token", user(userAlice), false, mapMissing, "1", true, true, false},
		{"mcp token with the map listed", withToken(userAlice, domain.MCPGrants{MapIDs: []uuid.UUID{mapPrivate}}), false, mapPrivate, "1", true, true, false},
		{"mcp token without the map listed", withToken(userAlice, domain.MCPGrants{MapIDs: []uuid.UUID{mapPublic}}), false, mapPrivate, "1", false, false, false},
		{"mcp token for all maps", withToken(userAlice, domain.MCPGrants{AllMaps: true}), false, mapPrivate, "1", true, true, false},
		{"mcp token refuses before any lookup", withToken(userAlice, domain.MCPGrants{}), true, mapPrivate, "1", false, false, false},
		{"screen with the map", screenOf(userAlice, mapPrivate), false, mapPrivate, "1", true, true, false},
		{"screen without the map", screenOf(userAlice, mapPublic), true, mapPrivate, "1", false, false, false},
		{"screen without any map", screenOf(userAlice), true, mapPrivate, "1", false, false, false},
		{"api key, map in scope with every version", withKey(userAlice, keyScoped), false, mapPublic, "7", true, true, false},
		{"api key, listed version", withKey(userAlice, keyScoped), false, mapPrivate, "1", true, true, false},
		{"api key, unlisted version", withKey(userAlice, keyScoped), false, mapPrivate, "2", true, false, false},
		{"api key scoped to no map", withKey(userAlice, keyNoMaps), false, mapPublic, "1", false, false, false},
		{"unscoped api key", withKey(userAlice, uuid.New()), false, mapPrivate, "1", true, true, false},
		{"api key lookup fails", withKey(userAlice, keyScoped), true, mapPrivate, "1", false, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pol := policy(tt.failing)

			got, err := pol.ScopeAllowsMap(t.Context(), tt.p, tt.mapID)
			check(t, got, err, tt.wantMap, tt.wantErr)

			got, err = pol.ScopeAllowsVersion(t.Context(), tt.p, tt.mapID, tt.version)
			check(t, got, err, tt.wantVersion, tt.wantErr)
		})
	}
}

func TestPolicy_FilterMapsByScope(t *testing.T) {
	t.Parallel()

	public, missing := domain.MapRecord{UUID: mapPublic}, domain.MapRecord{UUID: mapMissing}

	tests := []struct {
		name    string
		p       access.Principal
		failing bool
		want    []domain.MapRecord
		wantErr bool
	}{
		{"login token keeps all", user(userAlice), false, []domain.MapRecord{public, missing}, false},
		{"mcp token keeps its listed maps", withToken(userAlice, domain.MCPGrants{MapIDs: []uuid.UUID{mapMissing}}), false, []domain.MapRecord{missing}, false},
		{"mcp token without maps keeps none", withToken(userAlice, domain.MCPGrants{}), false, []domain.MapRecord{}, false},
		{"mcp token for all maps keeps all", withToken(userAlice, domain.MCPGrants{AllMaps: true}), false, []domain.MapRecord{public, missing}, false},
		{"screen keeps the maps it was sent", screenOf(userAlice, mapMissing), false, []domain.MapRecord{missing}, false},
		{"scoped api key keeps the maps in its scope", withKey(userAlice, keyScoped), false, []domain.MapRecord{public}, false},
		{"api key scoped to no map keeps none", withKey(userAlice, keyNoMaps), false, []domain.MapRecord{}, false},
		{"unscoped api key keeps all", withKey(userAlice, uuid.New()), false, []domain.MapRecord{public, missing}, false},
		{"api key lookup fails", withKey(userAlice, keyScoped), true, nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := policy(tt.failing).FilterMapsByScope(t.Context(), tt.p, []domain.MapRecord{public, missing})
			if (err != nil) != tt.wantErr || !slices.Equal(got, tt.want) {
				t.Errorf("FilterMapsByScope() = %v, %v, want %v (error: %v)", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestPolicy_CanActOnMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		p       access.Principal
		failing bool
		mapID   uuid.UUID
		act     access.Action
		want    bool
		wantErr bool
	}{
		{"admin, any action", user(userAdmin), false, mapPrivate, access.ActionDeleteMap, true, false},
		{"admin, even an unknown action", user(userAdmin), false, mapPrivate, access.Action(0), true, false},
		{"owner, even an unknown action", user(userAlice), false, mapPrivate, access.Action(99), true, false},
		{"global can_edit edits", user(userEditor), false, mapPrivate, access.ActionEditMap, true, false},
		{"global can_edit doesn't upload", user(userEditor), false, mapPrivate, access.ActionUploadVersion, false, false},
		{"global can_edit doesn't delete", user(userEditor), false, mapPrivate, access.ActionDeleteMap, false, false},
		{"global can_create uploads", user(userCreator), false, mapPrivate, access.ActionUploadVersion, true, false},
		{"global can_create doesn't edit", user(userCreator), false, mapPrivate, access.ActionEditMap, false, false},
		{"per-map can_edit edits", user(userGranted), false, mapPrivate, access.ActionEditMap, true, false},
		{"per-map can_edit uploads", user(userGranted), false, mapPrivate, access.ActionUploadVersion, true, false},
		{"per-map can_edit doesn't touch geo objects", user(userGranted), false, mapPrivate, access.ActionEditGeoObjects, false, false},
		{"per-map can_edit only covers its map", user(userGranted), false, mapPublic, access.ActionEditMap, false, false},
		{"nobody, unknown action", user(userNobody), false, mapPrivate, access.Action(0), false, false},
		{"nobody, missing map", user(userNobody), false, mapMissing, access.ActionEditMap, false, false},
		{caseUnknownUser, user(userGhost), false, mapPrivate, access.ActionEditMap, false, true},
		{caseLookupFails, user(userAdmin), true, mapPrivate, access.ActionEditMap, false, true},
		{"admin's api key without the map in scope", withKey(userAdmin, keyNoMaps), false, mapPrivate, access.ActionEditMap, false, false},
		{"admin's mcp token without the map", withToken(userAdmin, domain.MCPGrants{}), false, mapPrivate, access.ActionEditMap, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := policy(tt.failing).CanActOnMap(t.Context(), tt.p, tt.mapID, tt.act)
			check(t, got, err, tt.want, tt.wantErr)
		})
	}
}

func TestPolicy_MapAccess(t *testing.T) {
	t.Parallel()

	private := domain.MapRecord{UUID: mapPrivate, Owner: userAlice}
	public := domain.MapRecord{UUID: mapPublic, Owner: userAlice, VisibleToAll: true}

	tests := []struct {
		name    string
		p       access.Principal
		failing bool
		m       domain.MapRecord
		want    domain.MapAccess
		wantErr bool
	}{
		{"admin", user(userAdmin), false, private, domain.FullMapAccess(), false},
		{"owner", user(userAlice), false, private, domain.FullMapAccess(), false},
		{"global can_edit", user(userEditor), false, private, domain.MapAccess{CanEdit: true}, false},
		{"global can_create uploads", user(userCreator), false, private, domain.MapAccess{CanUploadVersion: true}, false},
		{"per-map can_edit edits and uploads", user(userGranted), false, private, domain.MapAccess{CanEdit: true, CanUploadVersion: true}, false},
		{"per-map can_edit only covers its map", user(userGranted), false, public, domain.MapAccess{}, false},
		{"per-map can_view grants no action", user(userViewer), false, private, domain.MapAccess{}, false},
		{"nobody on a public map", user(userNobody), false, public, domain.MapAccess{}, false},
		{caseUnknownUser, user(userGhost), false, private, domain.MapAccess{}, true},
		{caseLookupFails, user(userAdmin), true, private, domain.MapAccess{}, true},
		{"admin's api key without the map in scope", withKey(userAdmin, keyNoMaps), false, private, domain.MapAccess{}, false},
		{"owner's mcp token without the map", withToken(userAlice, domain.MCPGrants{}), false, private, domain.MapAccess{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := policy(tt.failing).MapAccess(t.Context(), tt.p, tt.m)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("MapAccess = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPolicy_CanAdminMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		p       access.Principal
		failing bool
		mapID   uuid.UUID
		want    bool
		wantErr bool
	}{
		{"admin", user(userAdmin), false, mapPrivate, true, false},
		{"admin, missing map", user(userAdmin), false, mapMissing, true, false},
		{"owner", user(userAlice), false, mapPrivate, true, false},
		{"global can_edit isn't enough", user(userEditor), false, mapPrivate, false, false},
		{"per-map can_edit isn't enough", user(userGranted), false, mapPrivate, false, false},
		{"nobody, missing map", user(userNobody), false, mapMissing, false, false},
		{caseUnknownUser, user(userGhost), false, mapPrivate, false, true},
		{caseLookupFails, user(userAlice), true, mapPrivate, false, true},
		{"mcp token without the map refuses before any lookup", withToken(userAdmin, domain.MCPGrants{}), true, mapPrivate, false, false},
		{"admin's api key with the map in scope", withKey(userAdmin, keyScoped), false, mapPrivate, true, false},
		{"admin's api key without the map in scope", withKey(userAdmin, keyNoMaps), false, mapPrivate, false, false},
		{"owner's api key without the map in scope", withKey(userAlice, keyNoMaps), false, mapPrivate, false, false},
		{"a scope doesn't grant administration", withKey(userNobody, keyScoped), false, mapPrivate, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := policy(tt.failing).CanAdminMap(t.Context(), tt.p, tt.mapID)
			check(t, got, err, tt.want, tt.wantErr)
		})
	}
}

func TestPolicy_CanViewMap(t *testing.T) {
	t.Parallel()

	private := domain.MapRecord{UUID: mapPrivate, Owner: userAlice}
	public := domain.MapRecord{UUID: mapPublic, Owner: userAlice, VisibleToAll: true}

	tests := []struct {
		name     string
		p        access.Principal
		failing  bool
		m        domain.MapRecord
		want     bool
		wantUser bool // UserCanViewMap's answer, which ignores the credential's scope
		wantErr  bool
	}{
		{"anyone sees a public map, without a lookup", user(userGhost), true, public, true, true, false},
		{"owner, without a lookup", user(userAlice), true, private, true, true, false},
		{"global can_view_all", user(userViewAll), false, private, true, true, false},
		{"global can_view_all_versions", user(userAllVers), false, private, true, true, false},
		{"global can_edit", user(userEditor), false, private, true, true, false},
		{"global can_create alone doesn't see it", user(userCreator), false, private, false, false, false},
		{"per-map can_view", user(userViewer), false, private, true, true, false},
		{"nobody", user(userNobody), false, private, false, false, false},
		{caseUnknownUser, user(userGhost), false, private, false, false, true},
		{"api key without the map in scope", withKey(userAlice, keyNoMaps), false, public, false, true, false},
		{"mcp token without the map", withToken(userAdmin, domain.MCPGrants{}), false, public, false, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pol := policy(tt.failing)

			got, err := pol.CanViewMap(t.Context(), tt.p, tt.m)
			check(t, got, err, tt.want, tt.wantErr)

			got, err = pol.UserCanViewMap(t.Context(), tt.p.Username, tt.m)
			check(t, got, err, tt.wantUser, tt.wantErr)
		})
	}
}

func TestPolicy_CanViewVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		p            access.Principal
		failing      bool
		mapID        uuid.UUID
		version      string
		want         bool
		wantErr      bool
		wantNotFound bool
	}{
		{"current version needs no grant", user(userNobody), false, mapPrivate, "2", true, false, false},
		{"current version needs no permission lookup", user(userGhost), false, mapPrivate, "2", true, false, false},
		{"nobody can't see an older version", user(userNobody), false, mapPrivate, "1", false, false, false},
		{"anonymous can't see an older version", user(""), false, mapPublic, "0", false, false, false},
		{"owner", user(userAlice), false, mapPrivate, "1", true, false, false},
		{"global can_view_all_versions", user(userAllVers), false, mapPrivate, "1", true, false, false},
		{"global can_edit", user(userEditor), false, mapPrivate, "1", true, false, false},
		{"global can_view_all covers only the current version", user(userViewAll), false, mapPrivate, "1", false, false, false},
		{"per-map can_view covers only the current version", user(userViewer), false, mapPrivate, "1", false, false, false},
		{"per-map can_edit", user(userGranted), false, mapPrivate, "1", true, false, false},
		{caseUnknownUser, user(userGhost), false, mapPrivate, "1", false, true, false},
		{"missing map", user(userAdmin), false, mapMissing, "1", false, true, true},
		{caseLookupFails, user(userAdmin), true, mapPrivate, "1", false, true, false},
		{"api key scope isn't consulted", withKey(userNobody, keyScoped), false, mapPrivate, "2", true, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := policy(tt.failing).CanViewVersion(t.Context(), tt.p, tt.mapID, tt.version)
			check(t, got, err, tt.want, tt.wantErr)

			if notFound := errors.Is(err, domain.ErrMapNotFound); notFound != tt.wantNotFound {
				t.Errorf("errors.Is(%v, domain.ErrMapNotFound) = %v, want %v", err, notFound, tt.wantNotFound)
			}
		})
	}
}

func TestPolicy_ViewableVersions(t *testing.T) {
	t.Parallel()

	m := domain.MapRecord{UUID: mapPrivate, Owner: userAlice, CurrentVersion: "2"}

	tests := []struct {
		name    string
		p       access.Principal
		failing bool
		want    []string
		wantErr bool
	}{
		{"owner sees every version", user(userAlice), false, []string{"3", "2", "1"}, false},
		{"global can_view_all_versions sees every version", user(userAllVers), false, []string{"3", "2", "1"}, false},
		{"per-map can_view sees the current version", user(userViewer), false, []string{"2"}, false},
		{"anonymous sees the current version", user(""), false, []string{"2"}, false},
		{"api key's version whitelist narrows every version", withKey(userAlice, keyScoped), false, []string{"1"}, false},
		{"api key's version whitelist narrows the current version", withKey(userViewer, keyScoped), false, []string{}, false},
		{"unscoped api key", withKey(userAlice, uuid.New()), false, []string{"3", "2", "1"}, false},
		{caseUnknownUser, user(userGhost), false, nil, true},
		{caseLookupFails, user(userAlice), true, nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			versions := []domain.MapVersionRecord{{Version: "3"}, {Version: "2"}, {Version: "1"}}

			got, err := policy(tt.failing).ViewableVersions(t.Context(), tt.p, m, versions)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ViewableVersions() error = %v, want error: %v", err, tt.wantErr)
			}

			names := []string{}
			for _, v := range got {
				names = append(names, v.Version)
			}

			if !tt.wantErr && !slices.Equal(names, tt.want) {
				t.Errorf("ViewableVersions() = %v, want %v", names, tt.want)
			}
		})
	}
}
