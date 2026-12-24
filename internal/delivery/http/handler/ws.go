package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/auth"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/usecase/access"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

const (
	// wsWriteTimeout keeps a peer that stopped reading from pinning its
	// goroutine.
	wsWriteTimeout = 10 * time.Second
	// wsPingInterval keeps idle connections alive through proxies and notices
	// vanished peers.
	wsPingInterval = 30 * time.Second
	wsPingTimeout  = 10 * time.Second
)

// eventAccess lets the event filtering rules be tested without a database.
type eventAccess interface {
	isAdmin(ctx context.Context, username string) (bool, error)
	canViewMap(ctx context.Context, mapID uuid.UUID, username string) (bool, error)
	isGroupMember(ctx context.Context, groupID uuid.UUID, username string) (bool, error)
}

type storeEventAccess struct{ st *postgres.Store }

func (a storeEventAccess) isAdmin(ctx context.Context, username string) (bool, error) {
	perms, err := a.st.GetPermissions(ctx, username)

	return perms.IsAdmin, err
}

// canViewMap applies the REST endpoints' rule, so a user hears of exactly the
// maps they could fetch.
func (a storeEventAccess) canViewMap(ctx context.Context, mapID uuid.UUID, username string) (bool, error) {
	m, err := a.st.GetMap(ctx, mapID)
	if err != nil {
		return false, err
	}

	p := auth.PrincipalFromContext(ctx)
	p.Username = username

	return access.New(a.st).CanViewMap(ctx, p, m)
}

func (a storeEventAccess) isGroupMember(ctx context.Context, groupID uuid.UUID, username string) (bool, error) {
	return a.st.IsGroupMember(ctx, groupID, username)
}

// mayReceive fails closed: a missed notice only delays a refresh, while a wrong
// one leaks the entity's existence.
func mayReceive(ctx context.Context, access eventAccess, username string, ev domain.Event) bool {
	// Resync notices never pass through this filter.
	if ev.Type != domain.TypeChange {
		return false
	}

	switch ev.Entity {
	case domain.EntityUser, domain.EntityGroup:
		// The users whose permissions changed refetch them, so their UI follows
		// at once rather than at their next page load.
		return isPermissionTarget(ctx, access, username, ev) || isAdminOf(ctx, access, username)
	case domain.EntityAPIKey, domain.EntityAPIKeyScope, domain.EntitySyncRemote, domain.EntityAuditLog:
		return isAdminOf(ctx, access, username)
	case domain.EntityMCPToken, domain.EntityAPIToken:
		return ev.Username == username || isAdminOf(ctx, access, username)
	}

	// A deleted map's visibility can't be evaluated, and clients need its id to
	// drop it.
	if ev.Entity == domain.EntityMap && ev.Action == domain.ActionDelete {
		return true
	}

	mapID, err := uuid.Parse(ev.MapID)
	if err != nil {
		// A map-scoped event without a map: admins only.
		return isAdminOf(ctx, access, username)
	}

	if isPermissionTarget(ctx, access, username, ev) {
		return true
	}

	ok, err := access.canViewMap(ctx, mapID, username)

	return err == nil && ok
}

// isPermissionTarget lets users hear of a change to their permissions,
// directly or through a group, even once it took their access away.
func isPermissionTarget(ctx context.Context, access eventAccess, username string, ev domain.Event) bool {
	if ev.Username != "" {
		return ev.Username == username
	}

	if slices.Contains(ev.Members, username) {
		return true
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

// WebSocketHandler serves GET /ws, pushing an domain.Event for every change the
// caller may see and {"type":"resync"} when it fell behind. The auth middleware
// also takes the token as ?token=, the only way a browser WebSocket can
// authenticate. Authentication happens once at the upgrade, so clients
// reconnect after refreshing; delivery is re-checked per event. The connection
// is send-only.
//
// Upgrades are accepted from the same origin and allowedOrigins. "*" there is
// safe only for a connection that authenticates with a bearer token; one
// authenticated by a client certificate, which the browser sends for any site,
// needs an origin listed by name.
func WebSocketHandler(st *postgres.Store, hub *events.Hub, allowedOrigins []string) http.HandlerFunc {
	return serveWebSocket(storeEventAccess{st: st}, hub, allowedOrigins)
}

// wsAcceptOptions treats "*" as no check and each exact origin as an
// OriginPattern, which Accept matches against "scheme://host" since it contains
// "://".
func wsAcceptOptions(allowedOrigins []string) *websocket.AcceptOptions {
	if slices.Contains(allowedOrigins, "*") {
		return &websocket.AcceptOptions{InsecureSkipVerify: true}
	}

	return &websocket.AcceptOptions{OriginPatterns: allowedOrigins}
}

// wsCertificateAcceptOptions always checks the Origin, against the origins
// listed by name: OriginPatterns are globs, so any entry that is a pattern is
// left out.
func wsCertificateAcceptOptions(allowedOrigins []string) *websocket.AcceptOptions {
	exact := slices.DeleteFunc(slices.Clone(allowedOrigins), func(origin string) bool {
		return !strings.Contains(origin, "://") || strings.ContainsAny(origin, `*?[\`)
	})

	return &websocket.AcceptOptions{OriginPatterns: exact}
}

func serveWebSocket(access eventAccess, hub *events.Hub, allowedOrigins []string) http.HandlerFunc {
	tokenOpts, certificateOpts := wsAcceptOptions(allowedOrigins), wsCertificateAcceptOptions(allowedOrigins)

	return func(w http.ResponseWriter, r *http.Request) {
		if !RequireAuthenticated(w, r) {
			return
		}

		opts := tokenOpts
		if auth.AuthenticatedByCertificate(r.Context()) {
			opts = certificateOpts
		}

		c, err := websocket.Accept(w, r, opts)
		if err != nil {
			return // Accept has already answered the request
		}

		defer func() { _ = c.CloseNow() }()

		// CloseRead services control frames and derives from r.Context(), so
		// the caller's identity stays available to the filter.
		ctx := c.CloseRead(r.Context())
		username := auth.UsernameFromContext(ctx)

		sub := hub.SubscribeUser(username, func(ctx context.Context, ev domain.Event) bool {
			return mayReceive(ctx, access, username, ev)
		})
		defer sub.Close()

		go keepAlive(ctx, c)

		pumpEvents(ctx, c, sub)
	}
}

func pumpEvents(ctx context.Context, c *websocket.Conn, sub *events.Subscription) {
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			switch {
			case errors.Is(err, events.ErrSignedOut):
				_ = c.Close(websocket.StatusPolicyViolation, "signed out")
			case errors.Is(err, events.ErrClosed):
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

// keepAlive drops c if the peer stops answering pings.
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
