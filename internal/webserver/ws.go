package webserver

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/access"
	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/store"
)

const (
	// wsWriteTimeout bounds one message write so a peer that stopped reading
	// can't pin its goroutine forever.
	wsWriteTimeout = 10 * time.Second
	// wsPingInterval keeps idle connections alive through proxies and notices
	// peers that vanished without closing.
	wsPingInterval = 30 * time.Second
	wsPingTimeout  = 10 * time.Second
)

// eventAccess answers the permission questions behind per-subscriber event
// filtering. The Store-backed implementation is storeEventAccess; the
// interface exists so the filtering rules are unit-testable without a
// database.
type eventAccess interface {
	isAdmin(ctx context.Context, username string) (bool, error)
	canViewMap(ctx context.Context, mapID uuid.UUID, username string) (bool, error)
	isGroupMember(ctx context.Context, groupID uuid.UUID, username string) (bool, error)
}

// storeEventAccess is the eventAccess backed by the real permission model.
type storeEventAccess struct{ st *store.Store }

func (a storeEventAccess) isAdmin(ctx context.Context, username string) (bool, error) {
	perms, err := a.st.GetPermissions(ctx, username)

	return perms.IsAdmin, err
}

// canViewMap applies the same visibility rule as the REST endpoints (see
// access.Policy.CanViewMap), to username and the credential scope in ctx, so
// a user is notified about precisely the maps they could fetch.
func (a storeEventAccess) canViewMap(ctx context.Context, mapID uuid.UUID, username string) (bool, error) {
	m, err := a.st.GetMap(ctx, mapID)
	if err != nil {
		return false, err
	}

	p := access.PrincipalFromContext(ctx)
	p.Username = username

	return access.New(a.st).CanViewMap(ctx, p, m)
}

func (a storeEventAccess) isGroupMember(ctx context.Context, groupID uuid.UUID, username string) (bool, error) {
	return a.st.IsGroupMember(ctx, groupID, username)
}

// mayReceive reports whether username should be told about ev. Events carry
// identifiers only, but even those shouldn't reach users who can't see the
// entity. Any lookup failure means "no": a missed notice only costs a delayed
// refresh, while a wrongly delivered one leaks the entity's existence.
func mayReceive(ctx context.Context, access eventAccess, username string, ev events.Event) bool {
	// Resync notices are synthesized by Subscription.Next and never pass
	// through this filter, so only change events are judged here.
	if ev.Type != events.TypeChange {
		return false
	}

	switch ev.Entity {
	case events.EntityUser, events.EntityGroup, events.EntityAPIKey, events.EntityAPIKeyScope,
		events.EntitySyncRemote, events.EntityAuditLog:
		return isAdminOf(ctx, access, username)
	case events.EntityMCPToken:
		return ev.Username == username || isAdminOf(ctx, access, username)
	}

	// The map row is gone, so its visibility can't be evaluated; the notice
	// is only the id of a deleted map, and clients need it to drop the map.
	if ev.Entity == events.EntityMap && ev.Action == events.ActionDelete {
		return true
	}

	mapID, err := uuid.Parse(ev.MapID)
	if err != nil {
		// A map-scoped event we couldn't attribute to a map: admins only.
		return isAdminOf(ctx, access, username)
	}

	if isPermissionTarget(ctx, access, username, ev) {
		return true
	}

	ok, err := access.canViewMap(ctx, mapID, username)

	return err == nil && ok
}

// isPermissionTarget reports whether ev is a permission change aimed at
// username — directly, or through a group they belong to. They must hear of a
// revocation even though they can no longer view the map.
func isPermissionTarget(ctx context.Context, access eventAccess, username string, ev events.Event) bool {
	if ev.Username != "" {
		return ev.Username == username
	}

	groupID, err := uuid.Parse(ev.GroupID)
	if err != nil {
		return false
	}

	member, err := access.isGroupMember(ctx, groupID, username)

	return err == nil && member
}

func isAdminOf(ctx context.Context, access eventAccess, username string) bool {
	admin, err := access.isAdmin(ctx, username)

	return err == nil && admin
}

// WebSocketHandler serves GET /ws: after the upgrade, the server pushes a JSON
// events.Event for every entity change the caller may see (see mayReceive),
// and a {"type":"resync"} when the client fell behind. The route must sit
// behind the auth middleware, which also accepts the bearer token as a
// ?token= query parameter — the only way a browser WebSocket can authenticate.
// Authentication happens once, at the upgrade: an open connection outlives its
// token, so clients reconnect after refreshing the session. Delivery is
// still re-checked per event, so revoked permissions stop notices at once
// (modulo the permission caches' short TTL).
//
// The connection is send-only; a client that sends data is disconnected.
//
// Upgrades are accepted from the same origin and from allowedOrigins, the
// same list that governs CORS for the rest of the API (see
// wsAcceptOptions). Accepting other origins is safe only because the
// connection authenticates with an explicit bearer token, never a cookie a
// foreign page could ride on.
func WebSocketHandler(st *store.Store, hub *events.Hub, allowedOrigins []string) http.HandlerFunc {
	return serveWebSocket(storeEventAccess{st: st}, hub, allowedOrigins)
}

// wsAcceptOptions turns the CORS origin list into Accept's origin check:
// "*" disables the check, and each exact origin ("https://app.example.com")
// becomes an OriginPattern, which Accept matches against the request's
// "scheme://host" because it contains "://". The request's own host is
// always accepted.
func wsAcceptOptions(allowedOrigins []string) *websocket.AcceptOptions {
	if slices.Contains(allowedOrigins, "*") {
		return &websocket.AcceptOptions{InsecureSkipVerify: true}
	}

	return &websocket.AcceptOptions{OriginPatterns: allowedOrigins}
}

func serveWebSocket(access eventAccess, hub *events.Hub, allowedOrigins []string) http.HandlerFunc {
	opts := wsAcceptOptions(allowedOrigins)

	return func(w http.ResponseWriter, r *http.Request) {
		if !RequireAuthenticated(w, r) {
			return
		}

		c, err := websocket.Accept(w, r, opts)
		if err != nil {
			return // Accept has already answered the request
		}

		defer func() { _ = c.CloseNow() }()

		// CloseRead services ping/pong/close frames, and its context ends
		// when the peer goes away. It derives from r.Context(), so the
		// caller's identity (and API-key scope) stays available to the filter.
		ctx := c.CloseRead(r.Context())
		username := auth.UsernameFromContext(ctx)

		sub := hub.Subscribe(func(ctx context.Context, ev events.Event) bool {
			return mayReceive(ctx, access, username, ev)
		})
		defer sub.Close()

		go keepAlive(ctx, c)

		pumpEvents(ctx, c, sub)
	}
}

// pumpEvents writes each event of sub to c until either side goes away.
func pumpEvents(ctx context.Context, c *websocket.Conn, sub *events.Subscription) {
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			if errors.Is(err, events.ErrClosed) {
				_ = c.Close(websocket.StatusGoingAway, "server shutting down")
			}

			return
		}

		writeCtx, cancel := context.WithTimeout(ctx, wsWriteTimeout)
		err = wsjson.Write(writeCtx, c, ev)

		cancel()

		if err != nil {
			return
		}
	}
}

// keepAlive pings c periodically and drops it if the peer stops answering.
func keepAlive(ctx context.Context, c *websocket.Conn) {
	ticker := time.NewTicker(wsPingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, wsPingTimeout)
			err := c.Ping(pingCtx)

			cancel()

			if err != nil {
				_ = c.CloseNow()

				return
			}
		}
	}
}
