package addresssync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

const (
	// defaultDebounce collects a burst of edits, such as an MCP bulk update,
	// into one run per map.
	defaultDebounce = 2 * time.Second
	// maxSkippedNames bounds how many skipped geo objects a state message
	// names.
	maxSkippedNames = 5
)

// Store is the part of *postgres.Store the Syncer uses.
type Store interface {
	GetMap(ctx context.Context, id uuid.UUID) (postgres.MapRecord, error)
	ListAddressSyncMaps(ctx context.Context) ([]postgres.MapRecord, error)
	ListGeoObjects(ctx context.Context, mapID uuid.UUID, version string, filter postgres.GeoObjectFilter) ([]postgres.GeoObjectRecord, error)
	SetAddressSyncState(ctx context.Context, state postgres.AddressSyncState) error
	DeleteAddressSyncState(ctx context.Context, mapID uuid.UUID) error
	PublishEvent(ev events.Event)
}

// Remote is the part of the address server's API the Syncer uses; *Client
// implements it.
type Remote interface {
	FindStreets(ctx context.Context, name, city, district string) ([]Street, error)
	FindHouseNumbers(ctx context.Context, streetID uuid.UUID, number int) ([]HouseNumber, error)
	ListGeoObjects(ctx context.Context, prefix string) ([]GeoObject, error)
	UpsertGeoObject(ctx context.Context, externalID string, input GeoObjectInput) error
	DeleteGeoObject(ctx context.Context, externalID string) error
}

// SyncerConfig configures NewSyncer.
type SyncerConfig struct {
	Store  Store
	Remote Remote
	Hub    *events.Hub
	// ServerID namespaces the external IDs, see ServerPrefix.
	ServerID uuid.UUID
	// Interval is how often every map is reconciled in full, which catches up
	// on changes no event announced and removes the objects of maps that were
	// deleted or switched off while this server was down.
	Interval time.Duration
	// Debounce defaults to two seconds.
	Debounce time.Duration
}

// Syncer pushes the current version's geo objects of every map with address
// sync enabled to the address server. Change events mark maps for a run; a
// periodic full run catches the rest. Only Run's goroutine talks to the
// address server, so runs never overlap.
type Syncer struct {
	cfg SyncerConfig

	mu    sync.Mutex
	dirty map[uuid.UUID]struct{}
	full  bool
	wake  chan struct{}
}

// NewSyncer returns a Syncer; call Run to start it.
func NewSyncer(cfg SyncerConfig) *Syncer {
	if cfg.Debounce <= 0 {
		cfg.Debounce = defaultDebounce
	}

	return &Syncer{cfg: cfg, dirty: map[uuid.UUID]struct{}{}, wake: make(chan struct{}, 1)}
}

// Run reconciles every map once, then follows change events and the
// interval until ctx is done or the hub closes.
func (s *Syncer) Run(ctx context.Context) {
	sub := s.cfg.Hub.Subscribe(func(_ context.Context, ev events.Event) bool { return isRelevant(ev) })
	defer sub.Close()

	go s.listen(ctx, sub)

	ticker := time.NewTicker(s.cfg.Interval)
	defer ticker.Stop()

	s.markAll()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.markAll()
		case <-s.wake:
		}

		// Let a burst of events settle before acting on it.
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.cfg.Debounce):
		}

		s.runPending(ctx)
	}
}

// isRelevant picks the events that can change what a map pushes: its geo
// objects, and the map itself (renamed, switched on or off, current version
// changed, deleted, copied or synced). The syncer's own state notices are
// left out so they don't trigger another run.
func isRelevant(ev events.Event) bool {
	if ev.Type == events.TypeResync {
		return true
	}

	switch ev.Entity {
	case events.EntityGeoObject:
		return true
	case events.EntityMap:
		return ev.Action != events.ActionAddressSync
	default:
		return false
	}
}

func (s *Syncer) listen(ctx context.Context, sub *events.Subscription) {
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			return
		}

		if ev.Type == events.TypeResync {
			s.markAll()
			continue
		}

		mapID, err := uuid.Parse(ev.MapID)
		if err != nil || !s.affectsPush(ctx, ev, mapID) {
			continue
		}

		s.mark(mapID)
	}
}

// affectsPush filters out geo object changes on maps that aren't pushed.
// Map changes always count, since switching sync off has to remove what was
// pushed. GetMap is cached, so this is cheap.
func (s *Syncer) affectsPush(ctx context.Context, ev events.Event, mapID uuid.UUID) bool {
	if ev.Entity != events.EntityGeoObject {
		return true
	}

	m, err := s.cfg.Store.GetMap(ctx, mapID)

	return err != nil || m.AddressSyncEnabled
}

func (s *Syncer) mark(mapID uuid.UUID) {
	s.mu.Lock()
	s.dirty[mapID] = struct{}{}
	s.mu.Unlock()
	s.signal()
}

func (s *Syncer) markAll() {
	s.mu.Lock()
	s.full = true
	s.mu.Unlock()
	s.signal()
}

func (s *Syncer) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// runPending runs everything marked so far.
func (s *Syncer) runPending(ctx context.Context) {
	s.mu.Lock()
	full, dirty := s.full, s.dirty
	s.full, s.dirty = false, map[uuid.UUID]struct{}{}
	s.mu.Unlock()

	if full {
		if err := s.ReconcileAll(ctx); err != nil && ctx.Err() == nil {
			slog.Error("address sync failed", "error", err)
		}

		return
	}

	for mapID := range dirty {
		if ctx.Err() != nil {
			return
		}

		s.ReconcileMap(ctx, mapID)
	}
}

// ReconcileAll reconciles every enabled map and removes the pushed objects
// of every other map, such as deleted ones.
func (s *Syncer) ReconcileAll(ctx context.Context) error {
	enabled, err := s.cfg.Store.ListAddressSyncMaps(ctx)
	if err != nil {
		return err
	}

	remote, err := s.cfg.Remote.ListGeoObjects(ctx, ServerPrefix(s.cfg.ServerID))
	if err != nil {
		err = fmt.Errorf("list pushed geo objects: %w", err)
		for _, m := range enabled {
			s.recordFailure(ctx, m.UUID, true, err)
		}

		return err
	}

	remoteByMap := map[uuid.UUID][]GeoObject{}

	for _, obj := range remote {
		if obj.ExternalID == nil {
			continue
		}

		if mapID, ok := mapIDFromExternalID(s.cfg.ServerID, *obj.ExternalID); ok {
			remoteByMap[mapID] = append(remoteByMap[mapID], obj)
		}
	}

	for _, m := range enabled {
		s.reconcileEnabled(ctx, m, remoteByMap[m.UUID])
		delete(remoteByMap, m.UUID)
	}

	var errs []error

	for mapID, objects := range remoteByMap {
		if err := s.deletePushed(ctx, objects); err != nil {
			errs = append(errs, fmt.Errorf("remove geo objects of map %s: %w", mapID, err))
		}
	}

	return errors.Join(errs...)
}

// ReconcileMap brings the address server in line with mapID: its geo objects
// are pushed while sync is on and removed otherwise, also once the map is
// gone. The outcome is recorded as the map's AddressSyncState.
func (s *Syncer) ReconcileMap(ctx context.Context, mapID uuid.UUID) {
	m, err := s.cfg.Store.GetMap(ctx, mapID)
	if err != nil && !errors.Is(err, postgres.ErrMapNotFound) {
		slog.Error("address sync failed", "map_id", mapID, "error", err)
		return
	}

	remote, listErr := s.cfg.Remote.ListGeoObjects(ctx, MapPrefix(s.cfg.ServerID, mapID))
	if listErr != nil {
		s.recordFailure(ctx, mapID, err == nil && m.AddressSyncEnabled, fmt.Errorf("list pushed geo objects: %w", listErr))
		return
	}

	if err == nil && m.AddressSyncEnabled {
		s.reconcileEnabled(ctx, m, remote)
		return
	}

	if deleteErr := s.deletePushed(ctx, remote); deleteErr != nil {
		slog.Error("address sync failed to remove geo objects", "map_id", mapID, "error", deleteErr)
		return
	}

	if len(remote) > 0 {
		slog.Info("address sync removed geo objects", "map_id", mapID, "deleted", len(remote))
	}

	// A deleted map's state went with it.
	if errors.Is(err, postgres.ErrMapNotFound) {
		return
	}

	if err := s.cfg.Store.DeleteAddressSyncState(ctx, mapID); err != nil {
		slog.Error("address sync failed to clear state", "map_id", mapID, "error", err)
	}
}

func (s *Syncer) deletePushed(ctx context.Context, objects []GeoObject) error {
	for _, obj := range objects {
		if obj.ExternalID == nil {
			continue
		}

		if err := s.cfg.Remote.DeleteGeoObject(ctx, *obj.ExternalID); err != nil {
			return err
		}
	}

	return nil
}

// reconcileEnabled pushes m's current version, given what the address
// server already holds for it.
func (s *Syncer) reconcileEnabled(ctx context.Context, m postgres.MapRecord, remote []GeoObject) {
	result, err := s.push(ctx, m, remote)
	if err != nil {
		s.recordFailure(ctx, m.UUID, true, err)
		return
	}

	state := postgres.AddressSyncState{
		MapUUID:    m.UUID,
		LastSyncAt: time.Now(),
		Status:     postgres.AddressSyncStatusOK,
		Message:    skippedMessage(result.skipped),
		Synced:     result.synced,
		Skipped:    len(result.skipped),
	}
	s.recordState(ctx, state)

	slog.Info("address sync finished", "map_id", m.UUID, "synced", result.synced, "upserted", result.upserted,
		"deleted", result.deleted, "skipped", len(result.skipped))
}

type pushResult struct {
	synced, upserted, deleted int
	skipped                   []string
}

func (s *Syncer) push(ctx context.Context, m postgres.MapRecord, remote []GeoObject) (pushResult, error) {
	var objects []postgres.GeoObjectRecord

	if m.CurrentVersion != "" {
		var err error

		objects, err = s.cfg.Store.ListGeoObjects(ctx, m.UUID, m.CurrentVersion, postgres.GeoObjectFilter{})
		if err != nil {
			return pushResult{}, err
		}
	}

	resolver := newAddressResolver(s.cfg.Remote)
	want := make(map[string]GeoObjectInput, len(objects))
	result := pushResult{skipped: []string{}}

	for _, obj := range objects {
		streetID, houseNumberID, ok, err := resolver.resolve(ctx, obj)
		if err != nil {
			return pushResult{}, err
		}

		if !ok {
			result.skipped = append(result.skipped, describe(obj))
			continue
		}

		want[ExternalID(s.cfg.ServerID, m.UUID, obj.UUID)] = toInput(obj, m.Name, streetID, houseNumberID)
	}

	p := diff(want, remote)

	for _, externalID := range slices.Sorted(maps.Keys(p.upserts)) {
		if err := s.cfg.Remote.UpsertGeoObject(ctx, externalID, p.upserts[externalID]); err != nil {
			return pushResult{}, fmt.Errorf("push geo object %s: %w", externalID, err)
		}
	}

	for _, externalID := range p.deletes {
		if err := s.cfg.Remote.DeleteGeoObject(ctx, externalID); err != nil {
			return pushResult{}, fmt.Errorf("remove geo object %s: %w", externalID, err)
		}
	}

	result.synced, result.upserted, result.deleted = len(want), len(p.upserts), len(p.deletes)

	return result, nil
}

func (s *Syncer) recordFailure(ctx context.Context, mapID uuid.UUID, enabled bool, err error) {
	slog.Error("address sync failed", "map_id", mapID, "error", err)

	if !enabled || ctx.Err() != nil {
		return
	}

	s.recordState(ctx, postgres.AddressSyncState{
		MapUUID:    mapID,
		LastSyncAt: time.Now(),
		Status:     postgres.AddressSyncStatusError,
		Message:    err.Error(),
	})
}

func (s *Syncer) recordState(ctx context.Context, state postgres.AddressSyncState) {
	if err := s.cfg.Store.SetAddressSyncState(ctx, state); err != nil {
		slog.Error("address sync failed to record state", "map_id", state.MapUUID, "error", err)
		return
	}

	id := state.MapUUID.String()
	s.cfg.Store.PublishEvent(events.Event{
		Type:   events.TypeChange,
		Entity: events.EntityMap,
		Action: events.ActionAddressSync,
		ID:     id,
		MapID:  id,
	})
}

// describe names obj for a skipped-objects message.
func describe(obj postgres.GeoObjectRecord) string {
	name := obj.Name
	if name == "" {
		name = obj.UUID.String()
	}

	if obj.Street == "" {
		return name + " (no street)"
	}

	return fmt.Sprintf("%s (%s)", name, strings.TrimSpace(obj.Street+" "+obj.HouseNumber))
}

// skippedMessage names up to maxSkippedNames skipped geo objects.
func skippedMessage(skipped []string) string {
	if len(skipped) == 0 {
		return ""
	}

	shown := skipped[:min(len(skipped), maxSkippedNames)]

	msg := "street not found on the address server: " + strings.Join(shown, ", ")
	if rest := len(skipped) - len(shown); rest > 0 {
		msg += fmt.Sprintf(" and %d more", rest)
	}

	return msg
}

// addressResolver finds a geo object's street and house number on the
// address server, asking once per distinct address within one run.
type addressResolver struct {
	remote       Remote
	streets      map[string]*Street
	houseNumbers map[string]*uuid.UUID
}

func newAddressResolver(remote Remote) *addressResolver {
	return &addressResolver{remote: remote, streets: map[string]*Street{}, houseNumbers: map[string]*uuid.UUID{}}
}

// resolve returns false when obj's street can't be matched unambiguously. A
// house number that isn't found leaves houseNumberID nil.
func (r *addressResolver) resolve(ctx context.Context, obj postgres.GeoObjectRecord) (streetID uuid.UUID, houseNumberID *uuid.UUID, ok bool, err error) {
	if strings.TrimSpace(obj.Street) == "" {
		return uuid.Nil, nil, false, nil
	}

	street, err := r.street(ctx, obj)
	if err != nil || street == nil {
		return uuid.Nil, nil, false, err
	}

	houseNumberID, err = r.houseNumber(ctx, street.ID, obj.HouseNumber)
	if err != nil {
		return uuid.Nil, nil, false, err
	}

	return street.ID, houseNumberID, true, nil
}

func (r *addressResolver) street(ctx context.Context, obj postgres.GeoObjectRecord) (*Street, error) {
	key := strings.ToLower(strings.Join([]string{obj.Street, obj.City, obj.CityDistrict}, "\x00"))
	if street, ok := r.streets[key]; ok {
		return street, nil
	}

	candidates, err := r.remote.FindStreets(ctx, strings.TrimSpace(obj.Street), strings.TrimSpace(obj.City), strings.TrimSpace(obj.CityDistrict))
	if err != nil {
		return nil, fmt.Errorf("find street %q: %w", obj.Street, err)
	}

	var found *Street
	if street, ok := selectStreet(obj, candidates); ok {
		found = &street
	}

	r.streets[key] = found

	return found, nil
}

func (r *addressResolver) houseNumber(ctx context.Context, streetID uuid.UUID, raw string) (*uuid.UUID, error) {
	number, addition, ok := parseHouseNumber(raw)
	if !ok {
		return nil, nil
	}

	key := strings.ToLower(streetID.String() + "\x00" + strings.TrimSpace(raw))
	if id, ok := r.houseNumbers[key]; ok {
		return id, nil
	}

	candidates, err := r.remote.FindHouseNumbers(ctx, streetID, number)
	if err != nil {
		return nil, fmt.Errorf("find house number %q: %w", raw, err)
	}

	var found *uuid.UUID
	if h, ok := selectHouseNumber(addition, candidates); ok {
		found = &h.ID
	}

	r.houseNumbers[key] = found

	return found, nil
}
