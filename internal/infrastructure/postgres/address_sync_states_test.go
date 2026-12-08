package postgres

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestAddressSyncFlag(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner, _ := mustCreateOIDCUser(t, s)
	mapID := mustCreateMap(t, s, owner)

	enable := true

	m, err := s.UpdateMap(t.Context(), mapID, domain.MapUpdate{Name: "synced", AddressSyncEnabled: &enable, UpdatedBy: owner})
	if err != nil || !m.AddressSyncEnabled {
		t.Fatalf("UpdateMap enabling = (%+v, %v), want enabled", m, err)
	}

	// A nil AddressSyncEnabled keeps the stored value.
	m, err = s.UpdateMap(t.Context(), mapID, domain.MapUpdate{Name: "renamed", UpdatedBy: owner})
	if err != nil || !m.AddressSyncEnabled {
		t.Fatalf("UpdateMap without flag = (%+v, %v), want still enabled", m, err)
	}

	enabled, err := s.ListAddressSyncMaps(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(enabled, func(m domain.MapRecord) bool { return m.UUID == mapID }) {
		t.Errorf("ListAddressSyncMaps misses %s", mapID)
	}
}

func TestAddressSyncState(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner, _ := mustCreateOIDCUser(t, s)
	mapID := mustCreateMap(t, s, owner)

	if _, err := s.GetAddressSyncState(t.Context(), mapID); !errors.Is(err, domain.ErrAddressSyncStateNotFound) {
		t.Errorf("GetAddressSyncState before any run = %v, want ErrAddressSyncStateNotFound", err)
	}

	for _, state := range []domain.AddressSyncState{
		{MapUUID: mapID, LastSyncAt: time.Now(), Status: domain.AddressSyncStatusError, Message: "down"},
		{MapUUID: mapID, LastSyncAt: time.Now(), Status: domain.AddressSyncStatusOK, Synced: 3, Skipped: 1},
	} {
		if err := s.SetAddressSyncState(t.Context(), state); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.GetAddressSyncState(t.Context(), mapID)
	if err != nil || got.Status != domain.AddressSyncStatusOK || got.Synced != 3 || got.Message != "" {
		t.Errorf("GetAddressSyncState = (%+v, %v), want the latest ok state", got, err)
	}

	if err := s.DeleteMap(t.Context(), mapID); err != nil {
		t.Fatal(err)
	}

	if _, err := s.GetAddressSyncState(t.Context(), mapID); !errors.Is(err, domain.ErrAddressSyncStateNotFound) {
		t.Errorf("GetAddressSyncState after DeleteMap = %v, want it deleted with the map", err)
	}

	if err := s.DeleteAddressSyncState(t.Context(), uuid.New()); err != nil {
		t.Errorf("DeleteAddressSyncState of unknown map = %v, want nil", err)
	}
}
