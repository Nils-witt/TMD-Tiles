package sync

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/store"
)

// publishSynced announces that a sync pass changed entity (of map mapID,
// optionally scoped to one version). Callers publish once per set of changes
// and only when something actually changed: a sync polls on a timer, so an
// unconditional notice would make every connected client refetch each tick.
func publishSynced(st *store.Store, entity string, mapID uuid.UUID, version string) {
	st.PublishEvent(events.Event{
		Type:    events.TypeChange,
		Entity:  entity,
		Action:  events.ActionSync,
		ID:      mapID.String(),
		MapID:   mapID.String(),
		Version: version,
	})
}

// mapChange tracks whether syncing one map changed the map itself, so that
// syncMap can publish a single notice at the end (even when it bails out
// part-way, since whatever it already applied is real).
type mapChange struct {
	st     *store.Store
	id     uuid.UUID
	before store.MapRecord
	isNew  bool // the map didn't exist locally before this pass
	known  bool // before is valid (the lookup didn't fail for another reason)
	pulled bool // at least one version was downloaded
}

// beginMapChange snapshots map id's local state before a sync pass touches it.
func beginMapChange(ctx context.Context, st *store.Store, id uuid.UUID) *mapChange {
	before, err := st.GetMap(ctx, id)

	return &mapChange{
		st:     st,
		id:     id,
		before: before,
		isNew:  errors.Is(err, store.ErrMapNotFound),
		known:  err == nil,
	}
}

// publish announces the map as changed if the pass created it, pulled a
// version, or altered a field a client displays.
func (c *mapChange) publish(ctx context.Context) {
	after, err := c.st.GetMap(ctx, c.id)
	if err != nil {
		return // gone or unreadable: nothing reliable to announce
	}

	if c.isNew || c.pulled || (c.known && !sameMapState(c.before, after)) {
		publishSynced(c.st, events.EntityMap, c.id, "")
	}
}

// sameMapState reports whether a and b agree on every field a client shows
// for a map; updated_at is excluded because every sync tick bumps it.
func sameMapState(a, b store.MapRecord) bool {
	return a.Name == b.Name &&
		a.Description == b.Description &&
		a.CurrentVersion == b.CurrentVersion &&
		a.VisibleToAll == b.VisibleToAll &&
		a.AnonymousAllowed == b.AnonymousAllowed
}
