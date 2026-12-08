package addresssync

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

type syncFixture struct {
	serverID uuid.UUID
	mapID    uuid.UUID
	street   Street
	house12a HouseNumber
	store    *fakeStore
	remote   *fakeRemote
	syncer   *Syncer
}

func newSyncFixture(t *testing.T) *syncFixture {
	t.Helper()

	street := Street{ID: uuid.New(), Name: testStreet, City: testCity}
	house12a := HouseNumber{ID: uuid.New(), StreetID: street.ID, Number: 12, NumberAddition: new("a")}

	f := &syncFixture{
		serverID: uuid.New(),
		mapID:    uuid.New(),
		street:   street,
		house12a: house12a,
		store:    newFakeStore(),
		remote:   newFakeRemote([]Street{street}, []HouseNumber{house12a}),
	}
	f.store.maps[f.mapID] = postgres.MapRecord{UUID: f.mapID, Name: "Hydrants", CurrentVersion: "1", AddressSyncEnabled: true}
	f.syncer = NewSyncer(SyncerConfig{
		Store:    f.store,
		Remote:   f.remote,
		Hub:      events.NewHub(),
		ServerID: f.serverID,
		Interval: time.Hour,
		Debounce: time.Millisecond,
	})

	return f
}

func (f *syncFixture) addObject(version, name, street, houseNumber string) postgres.GeoObjectRecord {
	obj := postgres.GeoObjectRecord{
		UUID: uuid.New(), MapUUID: f.mapID, Version: version, Name: name,
		Street: street, HouseNumber: houseNumber, City: testCity, Latitude: 50.7, Longitude: 7.1,
	}

	f.store.mu.Lock()
	f.store.objects[f.mapID] = append(f.store.objects[f.mapID], obj)
	f.store.mu.Unlock()

	return obj
}

func (f *syncFixture) setMap(update func(m *postgres.MapRecord)) {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()

	m := f.store.maps[f.mapID]
	update(&m)
	f.store.maps[f.mapID] = m
}

func TestReconcileMapPushesMatchedObjects(t *testing.T) {
	t.Parallel()

	f := newSyncFixture(t)
	withHouse := f.addObject("1", "Hydrant 1", testStreet, "12a")
	withoutHouse := f.addObject("1", "Hydrant 2", "hauptstraße", "99")
	f.addObject("1", "Hydrant 3", "Unknown Road", "1")

	f.syncer.ReconcileMap(t.Context(), f.mapID)

	pushed := f.remote.snapshot()
	if len(pushed) != 2 {
		t.Fatalf("pushed %d objects, want 2: %+v", len(pushed), pushed)
	}

	got := pushed[ExternalID(f.serverID, f.mapID, withHouse.UUID)]
	if got.StreetID != f.street.ID || got.HouseNumberID == nil || *got.HouseNumberID != f.house12a.ID || got.Group != "Hydrants" {
		t.Errorf("pushed %+v, want street %s, house number %s, group Hydrants", got, f.street.ID, f.house12a.ID)
	}

	if got := pushed[ExternalID(f.serverID, f.mapID, withoutHouse.UUID)]; got.HouseNumberID != nil {
		t.Errorf("unknown house number pushed as %s, want none", *got.HouseNumberID)
	}

	state := f.store.states[f.mapID]
	if state.Status != postgres.AddressSyncStatusOK || state.Synced != 2 || state.Skipped != 1 || state.Message == "" {
		t.Errorf("state = %+v, want ok with 2 synced and 1 skipped", state)
	}

	if f.remote.streetLooks != 2 {
		t.Errorf("looked up streets %d times, want 2 (one per distinct address)", f.remote.streetLooks)
	}

	upserts := f.remote.upserts
	f.syncer.ReconcileMap(t.Context(), f.mapID)

	if f.remote.upserts != upserts {
		t.Errorf("unchanged map upserted %d more objects", f.remote.upserts-upserts)
	}
}

func TestReconcileMapFollowsCurrentVersion(t *testing.T) {
	t.Parallel()

	f := newSyncFixture(t)
	f.addObject("1", "Old", testStreet, "")
	newer := f.addObject("2", "New", testStreet, "")

	f.syncer.ReconcileMap(t.Context(), f.mapID)
	f.setMap(func(m *postgres.MapRecord) { m.CurrentVersion = "2" })
	f.syncer.ReconcileMap(t.Context(), f.mapID)

	pushed := f.remote.snapshot()
	if _, ok := pushed[ExternalID(f.serverID, f.mapID, newer.UUID)]; !ok || len(pushed) != 1 {
		t.Errorf("pushed %+v, want only version 2's object", pushed)
	}
}

func TestReconcileMapRemovesWhenDisabled(t *testing.T) {
	t.Parallel()

	f := newSyncFixture(t)
	f.addObject("1", "Hydrant", testStreet, "")

	f.syncer.ReconcileMap(t.Context(), f.mapID)
	f.setMap(func(m *postgres.MapRecord) { m.AddressSyncEnabled = false })
	f.syncer.ReconcileMap(t.Context(), f.mapID)

	if pushed := f.remote.snapshot(); len(pushed) != 0 {
		t.Errorf("pushed %+v after disabling, want none", pushed)
	}

	if _, ok := f.store.states[f.mapID]; ok {
		t.Error("state kept after disabling")
	}
}

func TestReconcileAllRemovesDeletedMaps(t *testing.T) {
	t.Parallel()

	f := newSyncFixture(t)
	kept := f.addObject("1", "Hydrant", testStreet, "")
	deletedMapObject := ExternalID(f.serverID, uuid.New(), uuid.New())
	otherServerObject := ExternalID(uuid.New(), f.mapID, uuid.New())
	foreignObject := "import:1"

	for _, id := range []string{deletedMapObject, otherServerObject, foreignObject} {
		f.remote.objects[id] = GeoObjectInput{Name: id, StreetID: f.street.ID}
	}

	if err := f.syncer.ReconcileAll(t.Context()); err != nil {
		t.Fatal(err)
	}

	pushed := f.remote.snapshot()

	for _, id := range []string{ExternalID(f.serverID, f.mapID, kept.UUID), otherServerObject, foreignObject} {
		if _, ok := pushed[id]; !ok {
			t.Errorf("%s removed, want kept", id)
		}
	}

	if _, ok := pushed[deletedMapObject]; ok {
		t.Errorf("%s kept, want removed with its map", deletedMapObject)
	}
}

func TestRunPushesOnEvents(t *testing.T) {
	t.Parallel()

	f := newSyncFixture(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan struct{})

	go func() {
		defer close(done)

		f.syncer.Run(ctx)
	}()

	// Run's first full pass happens with no objects; wait for its state.
	waitFor(t, func() bool { _, ok := f.stateOf(); return ok })

	obj := f.addObject("1", "Hydrant", testStreet, "")
	f.syncer.cfg.Hub.Publish(events.Event{Entity: events.EntityGeoObject, Action: events.ActionCreate, ID: obj.UUID.String(), MapID: f.mapID.String()})

	waitFor(t, func() bool {
		_, ok := f.remote.snapshot()[ExternalID(f.serverID, f.mapID, obj.UUID)]
		return ok
	})

	cancel()
	<-done
}

func (f *syncFixture) stateOf() (postgres.AddressSyncState, bool) {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()

	state, ok := f.store.states[f.mapID]

	return state, ok
}

// waitFor polls cond until it holds or a few seconds pass.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}

		time.Sleep(10 * time.Millisecond)
	}
}
