package addresssync

import (
	"context"
	"maps"
	"strings"
	"sync"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// fakeStore holds maps and the current version's geo objects in memory.
type fakeStore struct {
	mu      sync.Mutex
	maps    map[uuid.UUID]postgres.MapRecord
	objects map[uuid.UUID][]postgres.GeoObjectRecord
	states  map[uuid.UUID]postgres.AddressSyncState
	events  []events.Event
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		maps:    map[uuid.UUID]postgres.MapRecord{},
		objects: map[uuid.UUID][]postgres.GeoObjectRecord{},
		states:  map[uuid.UUID]postgres.AddressSyncState{},
	}
}

func (f *fakeStore) GetMap(_ context.Context, id uuid.UUID) (postgres.MapRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	m, ok := f.maps[id]
	if !ok {
		return postgres.MapRecord{}, postgres.ErrMapNotFound
	}

	return m, nil
}

func (f *fakeStore) ListAddressSyncMaps(context.Context) ([]postgres.MapRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	enabled := []postgres.MapRecord{}

	for _, m := range f.maps {
		if m.AddressSyncEnabled {
			enabled = append(enabled, m)
		}
	}

	return enabled, nil
}

func (f *fakeStore) ListGeoObjects(_ context.Context, mapID uuid.UUID, version string, _ postgres.GeoObjectFilter) ([]postgres.GeoObjectRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	objects := []postgres.GeoObjectRecord{}

	for _, obj := range f.objects[mapID] {
		if obj.Version == version {
			objects = append(objects, obj)
		}
	}

	return objects, nil
}

func (f *fakeStore) SetAddressSyncState(_ context.Context, state postgres.AddressSyncState) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.states[state.MapUUID] = state

	return nil
}

func (f *fakeStore) DeleteAddressSyncState(_ context.Context, mapID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.states, mapID)

	return nil
}

func (f *fakeStore) PublishEvent(ev events.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.events = append(f.events, ev)
}

// fakeRemote is an in-memory address server.
type fakeRemote struct {
	mu           sync.Mutex
	streets      []Street
	houseNumbers []HouseNumber
	objects      map[string]GeoObjectInput
	upserts      int
	streetLooks  int
}

func newFakeRemote(streets []Street, houseNumbers []HouseNumber) *fakeRemote {
	return &fakeRemote{streets: streets, houseNumbers: houseNumbers, objects: map[string]GeoObjectInput{}}
}

func (f *fakeRemote) FindStreets(_ context.Context, name, _, _ string) ([]Street, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.streetLooks++
	found := []Street{}

	for _, s := range f.streets {
		if strings.Contains(strings.ToLower(s.Name), strings.ToLower(name)) {
			found = append(found, s)
		}
	}

	return found, nil
}

func (f *fakeRemote) FindHouseNumbers(_ context.Context, streetID uuid.UUID, number int) ([]HouseNumber, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	found := []HouseNumber{}

	for _, h := range f.houseNumbers {
		if h.StreetID == streetID && h.Number == number {
			found = append(found, h)
		}
	}

	return found, nil
}

func (f *fakeRemote) ListGeoObjects(_ context.Context, prefix string) ([]GeoObject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	found := []GeoObject{}

	for id, in := range f.objects {
		if strings.HasPrefix(id, prefix) {
			found = append(found, GeoObject{GeoObjectInput: in, ExternalID: new(id)})
		}
	}

	return found, nil
}

func (f *fakeRemote) UpsertGeoObject(_ context.Context, externalID string, input GeoObjectInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.upserts++
	f.objects[externalID] = input

	return nil
}

func (f *fakeRemote) DeleteGeoObject(_ context.Context, externalID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.objects, externalID)

	return nil
}

func (f *fakeRemote) snapshot() map[string]GeoObjectInput {
	f.mu.Lock()
	defer f.mu.Unlock()

	return maps.Clone(f.objects)
}
