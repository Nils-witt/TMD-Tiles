package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	kitauth "nilswitt.dev/tmd-kit/auth"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

const (
	wsTestAdmin  = "admin"
	wsTestAlice  = "alice"
	wsTestBob    = "bob"
	wsTestCarol  = "carol"
	wsTestDave   = "dave"
	wsTestErin   = "erin"
	wsTestUpdate = "update"
)

type fakeAccess struct {
	admins  map[string]bool
	viewers map[string]bool // "user|mapID"
	members map[string]bool // "user|groupID"
	err     error
}

func (f fakeAccess) isAdmin(_ context.Context, username string) (bool, error) {
	return f.admins[username], f.err
}

func (f fakeAccess) canViewMap(_ context.Context, mapID uuid.UUID, username string) (bool, error) {
	return f.viewers[username+"|"+mapID.String()], f.err
}

func (f fakeAccess) isGroupMember(_ context.Context, groupID uuid.UUID, username string) (bool, error) {
	return f.members[username+"|"+groupID.String()], f.err
}

func TestMayReceive(t *testing.T) {
	t.Parallel()

	mapA := uuid.NewString()
	group := uuid.NewString()

	access := fakeAccess{
		admins:  map[string]bool{wsTestAdmin: true},
		viewers: map[string]bool{"alice|" + mapA: true},
		members: map[string]bool{wsTestCarol + "|" + group: true},
	}

	change := func(entity, action string) domain.Event {
		return domain.Event{Type: domain.TypeChange, Entity: entity, Action: action, MapID: mapA}
	}

	tests := []struct {
		name string
		user string
		ev   domain.Event
		want bool
	}{
		{"viewer gets a geo object change", wsTestAlice, change(domain.EntityGeoObject, wsTestUpdate), true},
		{"non-viewer does not", wsTestBob, change(domain.EntityGeoObject, wsTestUpdate), false},
		{"viewer gets a map change", wsTestAlice, change(domain.EntityMap, wsTestUpdate), true},
		{"non-viewer does not get a map change", wsTestBob, change(domain.EntityMap, wsTestUpdate), false},
		{"everyone hears a map deletion", wsTestBob, change(domain.EntityMap, domain.ActionDelete), true},
		{
			"revoked user still hears their own revocation", wsTestBob,
			domain.Event{Type: domain.TypeChange, Entity: domain.EntityMapPermission, Action: "revoke", MapID: mapA, Username: wsTestBob},
			true,
		},
		{
			"other users don't hear someone else's grant", wsTestDave,
			domain.Event{Type: domain.TypeChange, Entity: domain.EntityMapPermission, Action: "grant", MapID: mapA, Username: wsTestBob},
			false,
		},
		{
			"viewer hears someone else's grant", wsTestAlice,
			domain.Event{Type: domain.TypeChange, Entity: domain.EntityMapPermission, Action: "grant", MapID: mapA, Username: wsTestBob},
			true,
		},
		{
			"group member hears the group's revocation", wsTestCarol,
			domain.Event{Type: domain.TypeChange, Entity: domain.EntityGroupMapPermission, Action: "revoke", MapID: mapA, GroupID: group},
			true,
		},
		{
			"non-member does not", wsTestDave,
			domain.Event{Type: domain.TypeChange, Entity: domain.EntityGroupMapPermission, Action: "revoke", MapID: mapA, GroupID: group},
			false,
		},
		{"admin gets user changes", wsTestAdmin, domain.Event{Type: domain.TypeChange, Entity: domain.EntityUser, Action: "create"}, true},
		{"non-admin doesn't get user changes", wsTestAlice, domain.Event{Type: domain.TypeChange, Entity: domain.EntityUser, Action: "create"}, false},
		{"user hears a change to their own account", wsTestBob, domain.Event{Type: domain.TypeChange, Entity: domain.EntityUser, Action: wsTestUpdate, Username: wsTestBob}, true},
		{"admin hears a change to someone's account", wsTestAdmin, domain.Event{Type: domain.TypeChange, Entity: domain.EntityUser, Action: wsTestUpdate, Username: wsTestBob}, true},
		{"others don't hear a change to someone's account", wsTestAlice, domain.Event{Type: domain.TypeChange, Entity: domain.EntityUser, Action: wsTestUpdate, Username: wsTestBob}, false},
		{"member hears a change to their group", wsTestCarol, domain.Event{Type: domain.TypeChange, Entity: domain.EntityGroup, Action: wsTestUpdate, GroupID: group}, true},
		{"admin hears a change to any group", wsTestAdmin, domain.Event{Type: domain.TypeChange, Entity: domain.EntityGroup, Action: wsTestUpdate, GroupID: group}, true},
		{"non-member doesn't hear a change to a group", wsTestDave, domain.Event{Type: domain.TypeChange, Entity: domain.EntityGroup, Action: wsTestUpdate, GroupID: group}, false},
		{
			"former member hears the group's deletion", wsTestErin,
			domain.Event{Type: domain.TypeChange, Entity: domain.EntityGroup, Action: domain.ActionDelete, GroupID: group, Members: []string{wsTestErin}},
			true,
		},
		{
			"outsider doesn't hear the group's deletion", wsTestDave,
			domain.Event{Type: domain.TypeChange, Entity: domain.EntityGroup, Action: domain.ActionDelete, GroupID: group, Members: []string{wsTestErin}},
			false,
		},
		{"non-admin doesn't get api key changes", wsTestAlice, domain.Event{Type: domain.TypeChange, Entity: domain.EntityAPIKey, Action: wsTestUpdate, Username: wsTestAlice}, false},
		{"non-admin doesn't get audit changes", wsTestAlice, domain.Event{Type: domain.TypeChange, Entity: domain.EntityAuditLog, Action: "create"}, false},
		{"non-admin doesn't get sync remote changes", wsTestAlice, domain.Event{Type: domain.TypeChange, Entity: domain.EntitySyncRemote, Action: wsTestUpdate}, false},
		{"unattributable map event is admin only (admin)", wsTestAdmin, domain.Event{Type: domain.TypeChange, Entity: domain.EntityGeoObject}, true},
		{"unattributable map event is admin only (viewer)", wsTestAlice, domain.Event{Type: domain.TypeChange, Entity: domain.EntityGeoObject}, false},
		{"owner hears of their mcp token", wsTestBob, domain.Event{Type: domain.TypeChange, Entity: domain.EntityMCPToken, Action: domain.ActionCreate, Username: wsTestBob}, true},
		{"admin hears of anyone's mcp token", wsTestAdmin, domain.Event{Type: domain.TypeChange, Entity: domain.EntityMCPToken, Action: domain.ActionCreate, Username: wsTestBob}, true},
		{"others don't hear of someone's mcp token", wsTestAlice, domain.Event{Type: domain.TypeChange, Entity: domain.EntityMCPToken, Action: domain.ActionCreate, Username: wsTestBob}, false},
		{"owner hears of their api token", wsTestBob, domain.Event{Type: domain.TypeChange, Entity: domain.EntityAPIToken, Action: domain.ActionCreate, Username: wsTestBob}, true},
		{"admin hears of anyone's api token", wsTestAdmin, domain.Event{Type: domain.TypeChange, Entity: domain.EntityAPIToken, Action: domain.ActionCreate, Username: wsTestBob}, true},
		{"others don't hear of someone's api token", wsTestAlice, domain.Event{Type: domain.TypeChange, Entity: domain.EntityAPIToken, Action: domain.ActionCreate, Username: wsTestBob}, false},
		{"non-change types are never delivered", wsTestAdmin, domain.Event{Type: "bogus", Entity: domain.EntityUser}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := mayReceive(context.Background(), access, tt.user, tt.ev); got != tt.want {
				t.Errorf("mayReceive(%s, %+v) = %v, want %v", tt.user, tt.ev, got, tt.want)
			}
		})
	}
}

func TestMayReceiveFailsClosedOnLookupError(t *testing.T) {
	t.Parallel()

	access := fakeAccess{
		admins:  map[string]bool{wsTestAdmin: true},
		viewers: map[string]bool{"alice|" + uuid.NewString(): true},
		err:     errors.New("db down"),
	}

	for _, ev := range []domain.Event{
		{Type: domain.TypeChange, Entity: domain.EntityUser},
		{Type: domain.TypeChange, Entity: domain.EntityMap, Action: wsTestUpdate, MapID: uuid.NewString()},
	} {
		if mayReceive(context.Background(), access, wsTestAdmin, ev) {
			t.Errorf("mayReceive(%+v) delivered despite a lookup error", ev)
		}
	}
}

// wsTestServer's empty username simulates a request that got past no
// authentication.
func wsTestServer(t *testing.T, access eventAccess, hub *events.Hub, username string, allowedOrigins ...string) *httptest.Server {
	t.Helper()

	h := serveWebSocket(access, hub, allowedOrigins)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if username != "" {
			r = r.WithContext(auth.ContextWithUsername(r.Context(), username))
		}

		h(w, r)
	}))
	t.Cleanup(srv.Close)

	return srv
}

// A completed WebSocket handshake leaves no body to close.
func closeBody(resp *http.Response) {
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
}

func dial(t *testing.T, srv *httptest.Server) *websocket.Conn {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	closeBody(resp)

	t.Cleanup(func() { _ = c.CloseNow() })

	return c
}

func readEvent(t *testing.T, c *websocket.Conn) domain.Event {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var ev domain.Event
	if err := wsjson.Read(ctx, c, &ev); err != nil {
		t.Fatalf("read: %v", err)
	}

	return ev
}

// waitForSubscriber ensures events published afterwards can't be missed.
func waitForSubscriber(t *testing.T, hub *events.Hub) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	for hub.Subscribers() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("handler never subscribed")
		}

		time.Sleep(5 * time.Millisecond)
	}
}

func TestWebSocketDeliversOnlyPermittedEvents(t *testing.T) {
	t.Parallel()

	visible, hidden := uuid.NewString(), uuid.NewString()
	access := fakeAccess{viewers: map[string]bool{"alice|" + visible: true}}
	hub := events.NewHub()

	defer hub.Close()

	c := dial(t, wsTestServer(t, access, hub, wsTestAlice))

	waitForSubscriber(t, hub)

	hub.Publish(domain.Event{Entity: domain.EntityGeoObject, Action: wsTestUpdate, ID: "x", MapID: hidden})
	hub.Publish(domain.Event{Entity: domain.EntityUser, Action: wsTestUpdate, ID: wsTestBob})
	hub.Publish(domain.Event{Entity: domain.EntityGeoObject, Action: wsTestUpdate, ID: "y", MapID: visible, Version: "3"})

	ev := readEvent(t, c)
	if ev.Type != domain.TypeChange || ev.ID != "y" || ev.MapID != visible || ev.Version != "3" {
		t.Errorf("first delivered event = %+v, want the visible geo object change", ev)
	}
}

func TestWebSocketRejectsUnauthenticated(t *testing.T) {
	t.Parallel()

	srv := wsTestServer(t, fakeAccess{}, events.NewHub(), "")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err == nil {
		t.Fatal("dial succeeded without authentication")
	}

	defer closeBody(resp)

	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("response = %v, want 401", resp)
	}
}

func TestWebSocketRejectsCrossOrigin(t *testing.T) {
	t.Parallel()

	srv := wsTestServer(t, fakeAccess{}, events.NewHub(), wsTestAlice)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {"https://evil.example"}},
	})
	if err == nil {
		t.Fatal("dial succeeded from a foreign origin")
	}

	defer closeBody(resp)

	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("response = %v, want 403", resp)
	}
}

func TestWebSocketOriginCheck(t *testing.T) {
	t.Parallel()

	const appOrigin = "https://app.example"

	tests := []struct {
		name    string
		allowed []string
		origin  string
		wantOK  bool
	}{
		{name: "listed origin", allowed: []string{appOrigin}, origin: appOrigin, wantOK: true},
		{name: "listed host with other scheme", allowed: []string{appOrigin}, origin: "http://app.example", wantOK: false},
		{name: "unlisted origin", allowed: []string{appOrigin}, origin: "https://evil.example", wantOK: false},
		{name: "wildcard", allowed: []string{"*"}, origin: "https://evil.example", wantOK: true},
		{name: "no list", origin: appOrigin, wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := wsTestServer(t, fakeAccess{}, events.NewHub(), wsTestAlice, tt.allowed...)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", &websocket.DialOptions{
				HTTPHeader: http.Header{"Origin": {tt.origin}},
			})
			closeBody(resp)

			if err == nil {
				_ = c.CloseNow()
			}

			if gotOK := err == nil; gotOK != tt.wantOK {
				t.Errorf("dial succeeded = %v, want %v (err %v)", gotOK, tt.wantOK, err)
			}
		})
	}
}

func TestWebSocketOriginCheckWithCertificate(t *testing.T) {
	t.Parallel()

	const (
		appOrigin  = "https://app.example"
		evilOrigin = "https://evil.example"
	)

	tests := []struct {
		name    string
		allowed []string
		origin  string // empty: the server's own
		wantOK  bool
	}{
		{name: "same origin", wantOK: true},
		{name: "same origin with a wildcard", allowed: []string{"*"}, wantOK: true},
		{name: "listed origin", allowed: []string{appOrigin}, origin: appOrigin, wantOK: true},
		{name: "listed origin next to a wildcard", allowed: []string{"*", appOrigin}, origin: appOrigin, wantOK: true},
		{name: "unlisted origin", allowed: []string{appOrigin}, origin: evilOrigin},
		{name: "wildcard", allowed: []string{"*"}, origin: evilOrigin},
		{name: "pattern", allowed: []string{"https://*"}, origin: evilOrigin},
		{name: "opaque origin", allowed: []string{"*"}, origin: "null"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := serveWebSocket(fakeAccess{}, events.NewHub(), tt.allowed)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ctx := kitauth.WithPrincipal(auth.ContextWithUsername(r.Context(), wsTestAlice), kitauth.Principal{Method: kitauth.MethodCertificate})
				h(w, r.WithContext(ctx))
			}))
			t.Cleanup(srv.Close)

			origin := tt.origin
			if origin == "" {
				origin = srv.URL
			}

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", &websocket.DialOptions{
				HTTPHeader: http.Header{"Origin": {origin}},
			})
			closeBody(resp)

			if err == nil {
				_ = c.CloseNow()
			}

			if gotOK := err == nil; gotOK != tt.wantOK {
				t.Errorf("dial succeeded = %v, want %v (err %v)", gotOK, tt.wantOK, err)
			}
		})
	}
}

func TestWebSocketClosesWhenHubCloses(t *testing.T) {
	t.Parallel()

	hub := events.NewHub()
	c := dial(t, wsTestServer(t, fakeAccess{}, hub, wsTestAlice))

	waitForSubscriber(t, hub)
	hub.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, _, err := c.Read(ctx)
	if got := websocket.CloseStatus(err); got != websocket.StatusGoingAway {
		t.Errorf("close status = %v (err %v), want StatusGoingAway", got, err)
	}
}
