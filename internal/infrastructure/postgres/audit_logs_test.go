package postgres

import (
	"slices"
	"testing"
	"time"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/events"
)

// userAuditActions returns the actions of username's account audit entries,
// oldest first.
func userAuditActions(t *testing.T, s *Store, username string) []string {
	t.Helper()

	entries, err := s.ListAuditLogs(t.Context(), domain.AuditLogFilter{EntityType: events.EntityUser, EntityID: username})
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}

	actions := make([]string, 0, len(entries))
	for _, e := range slices.Backward(entries) {
		actions = append(actions, e.Action)
	}

	return actions
}

func TestDeleteAuditLogsBefore(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	oldID, newID := uniqueName("old"), uniqueName("new")

	for _, id := range []string{oldID, newID} {
		if err := s.RecordAuditLog(t.Context(), "tester", "update", events.EntityGroup, id, ""); err != nil {
			t.Fatalf("RecordAuditLog: %v", err)
		}
	}

	mustExec(t, s, `UPDATE audit_logs SET occurred_at = $1 WHERE entity_id = $2`, time.Now().Add(-48*time.Hour), oldID)

	deleted, err := s.DeleteAuditLogsBefore(t.Context(), time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("DeleteAuditLogsBefore: %v", err)
	}

	if deleted < 1 {
		t.Errorf("deleted = %d, want at least the old entry", deleted)
	}

	for id, want := range map[string]int{oldID: 0, newID: 1} {
		entries, err := s.ListAuditLogs(t.Context(), domain.AuditLogFilter{EntityType: events.EntityGroup, EntityID: id})
		if err != nil {
			t.Fatalf("ListAuditLogs: %v", err)
		}

		if len(entries) != want {
			t.Errorf("entries for %s = %d, want %d", id, len(entries), want)
		}
	}
}
