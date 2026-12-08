package sync

import (
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

const maxLogEntriesPerRemote = 200

// LogStore is an in-memory ring buffer of recent sync activity per remote, for
// the admin UI. Every entry is also logged.
type LogStore struct {
	mu      sync.Mutex
	entries map[uuid.UUID][]postgres.SyncLogEntry
}

func newLogStore() *LogStore {
	return &LogStore{entries: make(map[uuid.UUID][]postgres.SyncLogEntry)}
}

func (s *LogStore) logf(remoteID uuid.UUID, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	slog.Info(msg, "remote_id", remoteID)
	s.record(remoteID, "info", msg)
}

// errf records an error entry. Each failure of a sync pass is recorded once,
// where it is finally handled: per map in remoteSyncer.syncOnce, since map
// syncs run concurrently and errgroup only surfaces the first failure, and per
// pass in remoteWorker.runOnce.
func (s *LogStore) errf(remoteID uuid.UUID, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	slog.Error(msg, "remote_id", remoteID)
	s.record(remoteID, "error", "ERROR: "+msg)
}

func (s *LogStore) record(remoteID uuid.UUID, level, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing := s.entries[remoteID]
	entries := make([]postgres.SyncLogEntry, len(existing), len(existing)+1)
	copy(entries, existing)
	entries = append(entries, postgres.SyncLogEntry{Time: time.Now(), Level: level, Message: msg})

	if len(entries) > maxLogEntriesPerRemote {
		entries = entries[len(entries)-maxLogEntriesPerRemote:]
	}

	s.entries[remoteID] = entries
}

// Logs never returns nil, so no activity encodes to [] rather than null.
func (s *LogStore) Logs(remoteID uuid.UUID) []postgres.SyncLogEntry {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries := s.entries[remoteID]
	out := make([]postgres.SyncLogEntry, len(entries))
	copy(out, entries)

	return out
}
