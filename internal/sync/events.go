package sync

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// publishSynced must only be called when something changed: syncs poll on a
// timer, so unconditional notices would make every client refetch each tick.
func publishSynced(st *postgres.Store, entity string, mapID uuid.UUID, version string) {
	st.PublishEvent(events.Event{
		Type:    events.TypeChange,
		Entity:  entity,
		Action:  events.ActionSync,
		ID:      mapID.String(),
		MapID:   mapID.String(),
		Version: version,
	})
}

// mapChange lets syncMap publish one notice at the end, even when it bails out
// part-way, since what it applied is real.
type mapChange struct {
	st     *postgres.Store
	id     uuid.UUID
	before domain.MapRecord
	isNew  bool // the map didn't exist locally before this pass
	known  bool // before is valid (the lookup didn't fail for another reason)
	pulled bool // at least one version was downloaded
}

func beginMapChange(ctx context.Context, st *postgres.Store, id uuid.UUID) *mapChange {
	before, err := st.GetMap(ctx, id)

	return &mapChange{
		st:     st,
		id:     id,
		before: before,
		isNew:  errors.Is(err, domain.ErrMapNotFound),
		known:  err == nil,
	}
}

// publish announces the map if the pass created it, pulled a version or changed
// a displayed field.
func (c *mapChange) publish(ctx context.Context) {
	after, err := c.st.GetMap(ctx, c.id)
	if err != nil {
		return // gone or unreadable: nothing reliable to announce
	}

	if c.isNew || c.pulled || (c.known && !sameMapState(c.before, after)) {
		publishSynced(c.st, events.EntityMap, c.id, "")
	}
}

// sameMapState ignores updated_at, which every sync bumps.
func sameMapState(a, b domain.MapRecord) bool {
	return a.Name == b.Name &&
		a.Description == b.Description &&
		a.CurrentVersion == b.CurrentVersion &&
		a.VisibleToAll == b.VisibleToAll &&
		a.AnonymousAllowed == b.AnonymousAllowed
}
