package sync

import (
	"context"
	"math/rand"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/events"
)

// listenerMinRetry and listenerMaxRetry bound runListener's reconnect
// backoff. They mirror the frontend's own reconnect policy for the same
// protocol (frontend/src/api/RealtimeConnection.ts: MIN_RETRY_MS/
// MAX_RETRY_MS), so both ends of the /ws connection behave consistently.
const (
	listenerMinRetry = 1 * time.Second
	listenerMaxRetry = 30 * time.Second
)

// syncedEntities are the events.Event.Entity values a sync pass actually
// mirrors (see internal/sync/events.go, sync.go, layers.go's publishSynced
// call sites). Any other entity a remote might send — user, group, api_key,
// audit_log, sync_remote, ... — never reaches this worker's API-key
// identity anyway (see mayReceive in internal/webserver/ws.go), but is
// filtered here too so a future broadening of delivery on the remote can't
// turn into spurious local sync passes.
var syncedEntities = map[string]bool{
	events.EntityMap:             true,
	events.EntityMapVersion:      true,
	events.EntityMapVersionLayer: true,
	events.EntityMapAlias:        true,
	events.EntityGeoObject:       true,
}

// runListener connects to remote's realtime change-event stream (client's
// own remote, via DialEvents) and, for as long as ctx isn't canceled, sends
// to trigger every time an event arrives that means this worker's next sync
// pass should run now rather than wait for the poll interval. A resync
// notice — the remote's hub telling this connection it fell behind — is
// treated the same as any relevant change, since the events it missed might
// include one.
//
// This is push-based acceleration layered on top of runRemote's existing
// poll loop, not a replacement for it: the connection can be down, the
// remote can predate this feature, and the remote's own permission
// filtering means this worker's API key may simply never be told about a
// given change (e.g. a brand-new map it has no visibility grant for yet).
// The poll loop remains the source of eventual consistency; runListener
// only ever makes it happen sooner.
//
// On a dial or read failure, runListener reconnects with an exponential
// backoff (listenerMinRetry..listenerMaxRetry, with jitter), logging each
// transition via logs so it's visible in the admin sync-remote log view.
func runListener(ctx context.Context, client *Client, remoteID uuid.UUID, remoteName string, trigger chan<- struct{}, logs *LogStore) {
	backoff := listenerMinRetry

	for ctx.Err() == nil {
		conn, err := client.DialEvents(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			logs.errf(remoteID, "sync remote %s (%s): realtime connection failed: %v", remoteName, remoteID, err)

			if !sleepFor(ctx, jitter(backoff)) {
				return
			}

			backoff = nextBackoff(backoff)

			continue
		}

		logs.logf(remoteID, "sync remote %s (%s): realtime connection established", remoteName, remoteID)

		backoff = listenerMinRetry

		readEvents(ctx, conn, trigger)

		_ = conn.Close(websocket.StatusNormalClosure, "")

		if ctx.Err() != nil {
			return
		}

		logs.logf(remoteID, "sync remote %s (%s): realtime connection lost, reconnecting", remoteName, remoteID)
	}
}

// readEvents reads events.Event messages from conn until it errors or
// closes (including ctx being canceled), sending to trigger for each one
// that means "sync now" (see runListener).
func readEvents(ctx context.Context, conn *websocket.Conn, trigger chan<- struct{}) {
	for {
		var ev events.Event
		if err := wsjson.Read(ctx, conn, &ev); err != nil {
			return
		}

		if ev.Type == events.TypeResync || (ev.Type == events.TypeChange && syncedEntities[ev.Entity]) {
			select {
			case trigger <- struct{}{}:
			default:
				// A trigger is already pending; no need to queue another.
			}
		}
	}
}

// sleepFor waits for d or ctx to be canceled, reporting false in the latter
// case so callers can stop without sleeping out the full backoff.
func sleepFor(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// jitter returns d plus up to 20% extra, so many workers reconnecting to
// the same remote at once (e.g. after it restarts) don't all retry in
// lockstep.
func jitter(d time.Duration) time.Duration {
	return d + time.Duration(rand.Int63n(int64(d)/5+1)) //nolint:gosec // jitter timing, not security-sensitive
}

// nextBackoff doubles d, capped at listenerMaxRetry.
func nextBackoff(d time.Duration) time.Duration {
	d *= 2
	if d > listenerMaxRetry {
		d = listenerMaxRetry
	}

	return d
}
