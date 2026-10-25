package sync

import (
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/store"
)

const maxLogEntriesPerRemote = 200

// LogStore is an in-memory ring buffer of recent sync activity per remote, for
// the admin UI. Every entry is also logged.
type LogStore struct {
	mu      sync.Mutex
	entries map[uuid.UUID][]store.SyncLogEntry
}

func newLogStore() *LogStore {
	return &LogStore{entries: make(map[uuid.UUID][]store.SyncLogEntry)}
}

func (s *LogStore) logf(remoteID uuid.UUID, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	slog.Info(msg, "remote_id", remoteID)
	s.record(remoteID, "info", msg)
}

// errf must be used for every error a sync pass encounters: map syncs run
// concurrently and errgroup only surfaces the first failure, so recording each
// one here is what makes the rest observable.
func (s *LogStore) errf(remoteID uuid.UUID, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	slog.Error(msg, "remote_id", remoteID)
	s.record(remoteID, "error", "ERROR: "+msg)
}

func (s *LogStore) record(remoteID uuid.UUID, level, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing := s.entries[remoteID]
	entries := make([]store.SyncLogEntry, len(existing), len(existing)+1)
	copy(entries, existing)
	entries = append(entries, store.SyncLogEntry{Time: time.Now(), Level: level, Message: msg})

	if len(entries) > maxLogEntriesPerRemote {
		entries = entries[len(entries)-maxLogEntriesPerRemote:]
	}

	s.entries[remoteID] = entries
}

// Logs never returns nil, so no activity encodes to [] rather than null.
func (s *LogStore) Logs(remoteID uuid.UUID) []store.SyncLogEntry {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries := s.entries[remoteID]
	out := make([]store.SyncLogEntry, len(entries))
	copy(out, entries)

	return out
}
