package webserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/access"
	"nilswitt.dev/tileserve-go/internal/access/accesstest"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/store"
)

func TestValidMapDescription(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		description string
		want        bool
	}{
		{"empty", "", true},
		{"at the cap", strings.Repeat("a", maxMapDescriptionLen), true},
		{"over the cap", strings.Repeat("a", maxMapDescriptionLen+1), false},
		{"multi-byte runes count once", strings.Repeat("ü", maxMapDescriptionLen), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := validMapDescription(tt.description); got != tt.want {
				t.Errorf("validMapDescription(%d runes) = %v, want %v", len([]rune(tt.description)), got, tt.want)
			}
		})
	}
}

func TestWriteStoreError(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("sentinel error")

	t.Run("sentinel error maps to its own status and message", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		writeStoreError(w, sentinel, sentinel, http.StatusNotFound, "not found", "internal failure")

		if w.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
		}

		if body := strings.TrimSpace(w.Body.String()); body != "not found" {
			t.Errorf("body = %q, want %q", body, "not found")
		}
	})

	t.Run("wrapped sentinel error still matches via errors.Is", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		wrapped := fmt.Errorf("context: %w", sentinel)
		writeStoreError(w, wrapped, sentinel, http.StatusBadRequest, "bad request", "internal failure")

		if w.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
		}
	})

	t.Run("other error falls back to 500", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		writeStoreError(w, errors.New("boom"), sentinel, http.StatusNotFound, "not found", "internal failure")

		if w.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want %d", w.Code, http.StatusInternalServerError)
		}

		if body := strings.TrimSpace(w.Body.String()); body != "internal failure" {
			t.Errorf("body = %q, want %q", body, "internal failure")
		}
	})
}

func mcpTokenContext(ctx context.Context, grants store.MCPTokenGrants) context.Context {
	return auth.ContextWithMCPToken(ctx, store.ResolvedMCPToken{ID: uuid.New(), Username: "alice", Grants: grants})
}

func TestRequireMapAdminRefusesUnlistedMapForMCPToken(t *testing.T) {
	t.Parallel()

	ctx := mcpTokenContext(t.Context(), store.MCPTokenGrants{MapIDs: []uuid.UUID{uuid.New()}})
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodPut, "/maps/x/owner", http.NoBody)

	if requireMapAdmin(rec, req, nil, uuid.New()) || rec.Code != http.StatusForbidden {
		t.Errorf("got status %d, want the request refused with %d", rec.Code, http.StatusForbidden)
	}
}

// The tests below pin down who may do what with a map, against an in-memory
// store holding this cast.
const (
	userAdmin   = "admin"       // global is_admin
	userEditor  = "editor"      // global can_edit
	userCreator = "creator"     // global can_create
	userViewAll = "viewall"     // global can_view_all
	userAllVers = "allversions" // global can_view_all_versions
	userOwner   = "owner"       // owns both maps, holds no global flag
	userGranted = "granted"     // per-map can_edit on mapPrivate
	userViewer  = "viewer"      // per-map can_view on mapPrivate
	userGeo     = "geo"         // per-map can_edit_geo_objects on mapPrivate
	userNobody  = "nobody"      // exists, holds nothing
	userGhost   = "ghost"       // doesn't exist, so its permission lookup fails
)

const caseStoreError = "store error fails"

var (
	mapPrivate = uuid.MustParse("00000000-0000-0000-0000-00000000a001") // current version 2
	mapPublic  = uuid.MustParse("00000000-0000-0000-0000-00000000a002") // visible to all, current version 1
	mapMissing = uuid.MustParse("00000000-0000-0000-0000-00000000a003") // doesn't exist
	keyScoped  = uuid.MustParse("00000000-0000-0000-0000-00000000b001") // mapPublic (all versions), mapPrivate (version 1)
	keyNoMaps  = uuid.MustParse("00000000-0000-0000-0000-00000000b002") // scoped to no map at all

	errStore = &accesstest.Store{Err: errors.New("database down")}
)

func authzStore() *accesstest.Store {
	return &accesstest.Store{
		Maps: map[uuid.UUID]store.MapRecord{
			mapPrivate: {UUID: mapPrivate, Owner: userOwner, CurrentVersion: "2"},
			mapPublic:  {UUID: mapPublic, Owner: userOwner, CurrentVersion: "1", VisibleToAll: true},
		},
		Permissions: map[string]store.Permissions{
			userAdmin:   {IsAdmin: true},
			userEditor:  {CanEdit: true},
			userCreator: {CanCreate: true},
			userViewAll: {CanViewAll: true},
			userAllVers: {CanViewAllVersions: true},
			userOwner:   {},
			userGranted: {},
			userViewer:  {},
			userGeo:     {},
			userNobody:  {},
		},
		MapPermissions: map[accesstest.MapUser]store.MapPermission{
			{MapID: mapPrivate, Username: userGranted}: {CanEdit: true},
			{MapID: mapPrivate, Username: userViewer}:  {CanView: true},
			{MapID: mapPrivate, Username: userGeo}:     {CanEditGeoObjects: true},
		},
		APIKeyScopes: map[uuid.UUID]map[uuid.UUID][]string{
			keyScoped: {mapPublic: nil, mapPrivate: {"1"}},
			keyNoMaps: {},
		},
	}
}

type principal func(context.Context) context.Context

func login(username string) principal {
	return func(ctx context.Context) context.Context { return auth.ContextWithUsername(ctx, username) }
}

func viaAPIKey(username string, key uuid.UUID) principal {
	return func(ctx context.Context) context.Context {
		return auth.ContextWithAPIKeyID(auth.ContextWithUsername(ctx, username), key)
	}
}

func viaMCP(username string, grants store.MCPTokenGrants) principal {
	return func(ctx context.Context) context.Context {
		return auth.ContextWithMCPToken(ctx, store.ResolvedMCPToken{ID: uuid.New(), Username: username, Grants: grants})
	}
}

const allowed = http.StatusOK

// checkStatus returns the status check answered with, or allowed if it let the
// request through.
func checkStatus(t *testing.T, who principal, check func(http.ResponseWriter, *http.Request) bool) int {
	t.Helper()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(who(t.Context()), http.MethodGet, "/", http.NoBody)
	ok := check(rec, req)

	switch {
	case ok && rec.Body.Len() > 0:
		t.Errorf("check let the request through but answered %d %q", rec.Code, rec.Body)
	case !ok && rec.Body.Len() == 0:
		t.Error("check stopped the request without answering it")
	}

	return rec.Code
}

func orFixture(st *accesstest.Store) *accesstest.Store {
	if st == nil {
		return authzStore()
	}

	return st
}

type mapAction func(w http.ResponseWriter, r *http.Request, st access.Store, mapID uuid.UUID) bool

var (
	editMap = func(w http.ResponseWriter, r *http.Request, st access.Store, id uuid.UUID) bool {
		return requireMapPermission(w, r, st, id, access.ActionEditMap)
	}
	deleteMap = func(w http.ResponseWriter, r *http.Request, st access.Store, id uuid.UUID) bool {
		return requireMapPermission(w, r, st, id, access.ActionDeleteMap)
	}
	uploadVersion = func(w http.ResponseWriter, r *http.Request, st access.Store, id uuid.UUID) bool {
		return requireMapPermission(w, r, st, id, access.ActionUploadVersion)
	}
	editGeoObjects = func(w http.ResponseWriter, r *http.Request, st access.Store, id uuid.UUID) bool {
		return requireMapPermission(w, r, st, id, access.ActionEditGeoObjects)
	}
	deleteGeoObjects = func(w http.ResponseWriter, r *http.Request, st access.Store, id uuid.UUID) bool {
		return requireMapPermission(w, r, st, id, access.ActionDeleteGeoObjects)
	}
)

func TestRequireMapPermission(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		who   principal
		st    *accesstest.Store // nil: authzStore()
		act   mapAction
		mapID uuid.UUID
		want  int
	}{
		{"admin edits", login(userAdmin), nil, editMap, mapPrivate, allowed},
		{"global can_edit edits", login(userEditor), nil, editMap, mapPrivate, allowed},
		{"owner edits", login(userOwner), nil, editMap, mapPrivate, allowed},
		{"per-map can_edit edits", login(userGranted), nil, editMap, mapPrivate, allowed},
		{"per-map can_view can't edit", login(userViewer), nil, editMap, mapPrivate, http.StatusForbidden},
		{"nobody can't edit", login(userNobody), nil, editMap, mapPrivate, http.StatusForbidden},
		{"a missing map is forbidden rather than not found", login(userNobody), nil, editMap, mapMissing, http.StatusForbidden},
		{"admin may act on a missing map", login(userAdmin), nil, editMap, mapMissing, allowed},
		{"unknown user fails", login(userGhost), nil, editMap, mapPrivate, http.StatusInternalServerError},
		{caseStoreError, login(userAdmin), errStore, editMap, mapPrivate, http.StatusInternalServerError},
		{"admin's api key with the map in scope", viaAPIKey(userAdmin, keyScoped), nil, editMap, mapPrivate, allowed},
		{"admin's api key without the map in scope", viaAPIKey(userAdmin, keyNoMaps), nil, editMap, mapPrivate, http.StatusForbidden},
		{"admin's mcp token without the map", viaMCP(userAdmin, store.MCPTokenGrants{}), nil, editMap, mapPrivate, http.StatusForbidden},
		{"admin's mcp token for all maps", viaMCP(userAdmin, store.MCPTokenGrants{AllMaps: true}), nil, editMap, mapPrivate, allowed},
		{"owner deletes", login(userOwner), nil, deleteMap, mapPrivate, allowed},
		{"global can_edit can't delete", login(userEditor), nil, deleteMap, mapPrivate, http.StatusForbidden},
		{"global can_create uploads", login(userCreator), nil, uploadVersion, mapPrivate, allowed},
		{"per-map can_edit uploads", login(userGranted), nil, uploadVersion, mapPrivate, allowed},
		{"global can_edit can't upload", login(userEditor), nil, uploadVersion, mapPrivate, http.StatusForbidden},
		{"per-map geo grant edits geo objects", login(userGeo), nil, editGeoObjects, mapPrivate, allowed},
		{"per-map can_edit can't edit geo objects", login(userGranted), nil, editGeoObjects, mapPrivate, http.StatusForbidden},
		{"per-map geo edit grant can't delete geo objects", login(userGeo), nil, deleteGeoObjects, mapPrivate, http.StatusForbidden},
		{"owner deletes geo objects", login(userOwner), nil, deleteGeoObjects, mapPrivate, allowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := orFixture(tt.st)

			got := checkStatus(t, tt.who, func(w http.ResponseWriter, r *http.Request) bool { return tt.act(w, r, st, tt.mapID) })
			if got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRequireMapAdmin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		who   principal
		st    *accesstest.Store // nil: authzStore()
		mapID uuid.UUID
		want  int
	}{
		{"admin", login(userAdmin), nil, mapPrivate, allowed},
		{"owner", login(userOwner), nil, mapPrivate, allowed},
		{"per-map can_edit isn't enough", login(userGranted), nil, mapPrivate, http.StatusForbidden},
		{"global can_edit isn't enough", login(userEditor), nil, mapPrivate, http.StatusForbidden},
		{"nobody", login(userNobody), nil, mapPrivate, http.StatusForbidden},
		{"a missing map is forbidden rather than not found", login(userNobody), nil, mapMissing, http.StatusForbidden},
		{"unknown user fails", login(userGhost), nil, mapPrivate, http.StatusInternalServerError},
		{caseStoreError, login(userAdmin), errStore, mapPrivate, http.StatusInternalServerError},
		{"mcp token without the map is refused before any lookup", viaMCP(userAdmin, store.MCPTokenGrants{}), errStore, mapPrivate, http.StatusForbidden},
		{"owner's api key with the map in scope", viaAPIKey(userOwner, keyScoped), nil, mapPrivate, allowed},
		{"owner's api key without the map in scope", viaAPIKey(userOwner, keyNoMaps), nil, mapPrivate, http.StatusForbidden},
		{"admin's api key without the map in scope", viaAPIKey(userAdmin, keyNoMaps), nil, mapPrivate, http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := orFixture(tt.st)

			got := checkStatus(t, tt.who, func(w http.ResponseWriter, r *http.Request) bool { return requireMapAdmin(w, r, st, tt.mapID) })
			if got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGetViewableMap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		who   principal
		st    *accesstest.Store // nil: authzStore()
		mapID uuid.UUID
		want  int
	}{
		{"anyone sees a public map", login(userNobody), nil, mapPublic, allowed},
		{"even an unknown user sees a public map", login(userGhost), nil, mapPublic, allowed},
		{"owner", login(userOwner), nil, mapPrivate, allowed},
		{"global can_view_all", login(userViewAll), nil, mapPrivate, allowed},
		{"global can_view_all_versions", login(userAllVers), nil, mapPrivate, allowed},
		{"global can_edit", login(userEditor), nil, mapPrivate, allowed},
		{"global can_create alone doesn't see it", login(userCreator), nil, mapPrivate, http.StatusForbidden},
		{"per-map can_view", login(userViewer), nil, mapPrivate, allowed},
		{"per-map geo grant", login(userGeo), nil, mapPrivate, allowed},
		{"nobody", login(userNobody), nil, mapPrivate, http.StatusForbidden},
		{"unknown user on a private map fails", login(userGhost), nil, mapPrivate, http.StatusInternalServerError},
		{"missing map", login(userAdmin), nil, mapMissing, http.StatusNotFound},
		{caseStoreError, login(userAdmin), errStore, mapPrivate, http.StatusInternalServerError},
		{"api key with the map in scope", viaAPIKey(userOwner, keyScoped), nil, mapPrivate, allowed},
		{"api key without the map in scope, public map", viaAPIKey(userAdmin, keyNoMaps), nil, mapPublic, http.StatusForbidden},
		{"mcp token without the map, public map", viaMCP(userAdmin, store.MCPTokenGrants{}), nil, mapPublic, http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := orFixture(tt.st)

			got := checkStatus(t, tt.who, func(w http.ResponseWriter, r *http.Request) bool {
				_, ok := getViewableMap(w, r, st, tt.mapID)
				return ok
			})
			if got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRequireVersionView(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		who     principal
		st      *accesstest.Store // nil: authzStore()
		mapID   uuid.UUID
		version string
		want    int
	}{
		{"current version needs no grant", login(userNobody), nil, mapPrivate, "2", allowed},
		{"current version needs no permission lookup", login(userGhost), nil, mapPrivate, "2", allowed},
		{"nobody can't see an older version", login(userNobody), nil, mapPrivate, "1", http.StatusForbidden},
		{"anonymous can't see an older version", login(""), nil, mapPublic, "0", http.StatusForbidden},
		{"owner sees an older version", login(userOwner), nil, mapPrivate, "1", allowed},
		{"global can_view_all_versions", login(userAllVers), nil, mapPrivate, "1", allowed},
		{"global can_edit", login(userEditor), nil, mapPrivate, "1", allowed},
		{"global can_view_all covers only the current version", login(userViewAll), nil, mapPrivate, "1", http.StatusForbidden},
		{"per-map can_view covers only the current version", login(userViewer), nil, mapPrivate, "1", http.StatusForbidden},
		{"per-map can_edit", login(userGranted), nil, mapPrivate, "1", allowed},
		{"per-map geo grant", login(userGeo), nil, mapPrivate, "1", allowed},
		{"unknown user on an older version fails", login(userGhost), nil, mapPrivate, "1", http.StatusInternalServerError},
		{"missing map", login(userAdmin), nil, mapMissing, "1", http.StatusNotFound},
		{caseStoreError, login(userAdmin), errStore, mapPrivate, "1", http.StatusInternalServerError},
		// The credential's version scope is resolveVersionSegment's job.
		{"api key scope isn't consulted", viaAPIKey(userAdmin, keyNoMaps), nil, mapPrivate, "1", allowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := orFixture(tt.st)

			got := checkStatus(t, tt.who, func(w http.ResponseWriter, r *http.Request) bool {
				return requireVersionView(w, r, st, tt.mapID, tt.version)
			})
			if got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestServeMapVersionFileHandlerMethods needs no store: other methods are
// refused before the map is looked up.
func TestServeMapVersionFileHandlerMethods(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		t.Run(strings.ToLower(method), func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), method, "/maps/"+uuid.NewString()+"/version/1/0/0/0.png", nil)
			w := httptest.NewRecorder()

			ServeMapVersionFileHandler(nil, t.TempDir(), AnonymousTileAccess{}).ServeHTTP(w, r)

			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s status = %d, want %d", method, w.Code, http.StatusMethodNotAllowed)
			}

			if got := w.Header().Get("Allow"); got != "GET, HEAD" {
				t.Errorf("Allow = %q, want %q", got, "GET, HEAD")
			}
		})
	}
}

func TestFilesOnly(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "3", "1"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "3", "1", "2.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}

	server := http.FileServer(filesOnly{http.Dir(dir)})

	tests := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{name: "tile file", path: "/3/1/2.png", wantStatus: http.StatusOK},
		{name: "directory", path: "/3/1/", wantStatus: http.StatusNotFound},
		{name: "directory without slash", path: "/3", wantStatus: http.StatusNotFound},
		{name: "root", path: "/", wantStatus: http.StatusNotFound},
		{name: "missing file", path: "/3/1/9.png", wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := httptest.NewRecorder()
			server.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))

			if w.Code != tt.wantStatus {
				t.Errorf("GET %s status = %d, want %d", tt.path, w.Code, tt.wantStatus)
			}
		})
	}
}

func TestAnonymousTileAccessSharedCacheable(t *testing.T) {
	t.Parallel()

	_, internal, err := net.ParseCIDR("10.0.0.0/8")
	if err != nil {
		t.Fatalf("parse cidr: %v", err)
	}

	tests := []struct {
		name     string
		access   AnonymousTileAccess
		username string
		want     bool
	}{
		{name: "anonymous request without subnet restriction", want: true},
		{name: "authenticated request", username: "alice", want: false},
		{name: "anonymous request limited to subnets", access: AnonymousTileAccess{AllowedSubnets: []*net.IPNet{internal}}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/maps/x/version/1/0/0/0.png", nil)
			if tt.username != "" {
				r = r.WithContext(auth.ContextWithUsername(r.Context(), tt.username))
			}

			if got := tt.access.sharedCacheable(r); got != tt.want {
				t.Errorf("sharedCacheable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTileCacheControl(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		versionSegment  string
		sharedCacheable bool
		want            string
	}{
		{name: "public numbered version", versionSegment: "3", sharedCacheable: true, want: "public, max-age=31536000, immutable"},
		{name: "public current version", versionSegment: currentVersionKeyword, sharedCacheable: true, want: "public, max-age=60"},
		{name: "public alias", versionSegment: "beta", sharedCacheable: true, want: "public, max-age=60"},
		{name: "private numbered version", versionSegment: "3", want: "private, max-age=3600"},
		{name: "private current version", versionSegment: currentVersionKeyword, want: "private, max-age=60"},
		{name: "private alias", versionSegment: "release", want: "private, max-age=60"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tileCacheControl(tt.versionSegment, tt.sharedCacheable); got != tt.want {
				t.Errorf("tileCacheControl(%q, %v) = %q, want %q", tt.versionSegment, tt.sharedCacheable, got, tt.want)
			}
		})
	}
}
