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

// The retry bounds match the frontend's RealtimeConnection.ts, so both ends of
// /ws behave alike.
const (
	listenerMinRetry = 1 * time.Second
	listenerMaxRetry = 30 * time.Second
)

// syncedEntities filters out entities a sync never mirrors. mayReceive on the
// remote already withholds them from an API key, but this keeps a future
// broadening there from causing spurious syncs.
var syncedEntities = map[string]bool{
	events.EntityMap:             true,
	events.EntityMapVersion:      true,
	events.EntityMapVersionLayer: true,
	events.EntityMapAlias:        true,
	events.EntityGeoObject:       true,
}

// runListener sends to trigger whenever the remote's /ws reports a change this
// worker mirrors, or a resync notice, which may hide one. It only speeds up
// runRemote's poll loop, which stays the source of eventual consistency: the
// connection can be down, the remote may predate /ws, and permission filtering
// may hide a change. It reconnects with jittered exponential backoff.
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

// readEvents returns when conn errors or closes, including on ctx's
// cancellation.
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
				// A trigger is already pending.
			}
		}
	}
}

// sleepFor reports false if ctx was canceled first.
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

// jitter adds up to 20%, so workers reconnecting to a restarted remote don't
// retry in lockstep.
func jitter(d time.Duration) time.Duration {
	return d + time.Duration(rand.Int63n(int64(d)/5+1)) //nolint:gosec // jitter timing, not security-sensitive
}

func nextBackoff(d time.Duration) time.Duration {
	d *= 2
	if d > listenerMaxRetry {
		d = listenerMaxRetry
	}

	return d
}
