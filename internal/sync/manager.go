package sync

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/httputil"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/tilearchive"
)

// reconcileInterval: there's no config-change push, so Manager polls
// sync_remotes and diffs.
const reconcileInterval = 30 * time.Second

// ErrRemoteNotRunning reports a remote without a worker: unknown or disabled.
var ErrRemoteNotRunning = errors.New("sync remote is not currently running")

type runningWorker struct {
	cancel  context.CancelFunc
	trigger chan struct{}
	config  domain.SyncRemote
	done    chan struct{} // closed when the worker goroutine returns
}

// Manager runs one sync worker per enabled sync remote, reconciling them with
// the database periodically (see Start). All workers authenticate as this
// server's own key pair and UUID. Construct it with NewManager.
type Manager struct {
	st         *postgres.Store
	dataRoot   string
	perms      tilearchive.ArchivePerms
	privateKey *rsa.PrivateKey
	serverUUID uuid.UUID
	logs       *LogStore

	mu      sync.Mutex
	workers map[uuid.UUID]*runningWorker

	// reconcileMu keeps two reconcile calls from both starting a worker for the
	// same new remote and leaking one.
	reconcileMu sync.Mutex
}

// NewManager signs every outbound request with privateKey, naming serverUUID as
// `kid`.
func NewManager(st *postgres.Store, dataRoot string, perms tilearchive.ArchivePerms, privateKey *rsa.PrivateKey, serverUUID uuid.UUID) *Manager {
	return &Manager{
		st:         st,
		dataRoot:   dataRoot,
		perms:      perms,
		privateKey: privateKey,
		serverUUID: serverUUID,
		logs:       newLogStore(),
		workers:    make(map[uuid.UUID]*runningWorker),
	}
}

// Logs returns id's recent sync activity, oldest first.
func (m *Manager) Logs(id uuid.UUID) []domain.SyncLogEntry {
	return m.logs.Logs(id)
}

// Start runs the reconciler until ctx is canceled, then stops every worker.
func (m *Manager) Start(ctx context.Context) {
	slog.Info("sync manager starting", "reconcile_interval", reconcileInterval)

	m.reconcile(ctx)

	ticker := time.NewTicker(reconcileInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			m.Stop()
			slog.Info("sync manager stopped")

			return
		case <-ticker.C:
			m.reconcile(ctx)
		}
	}
}

// Reconcile reconciles immediately, so a new remote's worker starts without
// waiting for reconcileInterval. ctx only bounds the database reads; started
// workers run independently, so a request context is fine.
func (m *Manager) Reconcile(ctx context.Context) {
	m.reconcile(ctx)
}

// reconcile starts workers for new enabled remotes, stops removed or disabled
// ones and restarts reconfigured ones.
func (m *Manager) reconcile(ctx context.Context) {
	m.reconcileMu.Lock()
	defer m.reconcileMu.Unlock()

	remotes, err := m.st.ListSyncRemotes(ctx)
	if err != nil {
		slog.Error("sync manager failed to list remotes", "error", err)
		return
	}

	// Make sure the account owning mirrored content exists before any worker
	// starts.
	if len(remotes) > 0 {
		if err := m.st.EnsureSyncUser(ctx); err != nil {
			slog.Error("sync manager failed to ensure sync user", "error", err)
			return
		}
	}

	desired := make(map[uuid.UUID]domain.SyncRemote, len(remotes))

	for _, r := range remotes {
		if r.Enabled {
			desired[r.ID] = r
		}
	}

	m.mu.Lock()

	var stopped []*runningWorker

	restart := make(map[uuid.UUID]domain.SyncRemote)

	for id, w := range m.workers {
		r, ok := desired[id]
		switch {
		case !ok:
			m.logs.logf(id, "sync manager: stopping worker for remote %s (%s): removed or disabled", w.config.Name, id)
			w.cancel()
			stopped = append(stopped, w)

			delete(m.workers, id)
		case configChanged(w.config, r):
			m.logs.logf(id, "sync manager: restarting worker for remote %s (%s): configuration changed", w.config.Name, id)
			w.cancel()
			stopped = append(stopped, w)
			restart[id] = r

			delete(m.workers, id)
		}
	}

	m.mu.Unlock()

	// Wait for canceled workers to exit before starting replacements, or old
	// and new could race on the same map directories.
	for _, w := range stopped {
		<-w.done
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for id, r := range restart {
		m.logs.logf(id, "sync manager: starting worker for remote %s (%s)", r.Name, id)
		m.startWorkerLocked(r)
	}

	for id, r := range desired {
		if _, ok := m.workers[id]; ok {
			continue
		}

		m.logs.logf(id, "sync manager: starting worker for remote %s (%s)", r.Name, id)
		m.startWorkerLocked(r)
	}
}

// configChanged ignores the map selection, which every sync pass reads fresh.
func configChanged(running, current domain.SyncRemote) bool {
	return running.BaseURL != current.BaseURL ||
		running.PollIntervalSec != current.PollIntervalSec ||
		running.SyncAllMaps != current.SyncAllMaps ||
		running.SyncNewMaps != current.SyncNewMaps ||
		running.SyncGeoObjects != current.SyncGeoObjects
}

// startWorkerLocked must be called with m.mu held. The worker's context is
// independent of the reconcile's, which may be a request's; only cancel ends
// it.
func (m *Manager) startWorkerLocked(remote domain.SyncRemote) {
	// Remotes added before base URLs were checked keep running; editing one
	// enforces the rule.
	if err := httputil.ValidateBaseURL(remote.BaseURL, false); err != nil {
		slog.Warn("sync remote base url is insecure or invalid; edit it to use https",
			"sync_remote_id", remote.ID, "base_url", remote.BaseURL, "error", err)
	}

	workerCtx, cancel := context.WithCancel(context.Background())
	trigger := make(chan struct{}, 1)
	done := make(chan struct{})

	m.workers[remote.ID] = &runningWorker{cancel: cancel, trigger: trigger, config: remote, done: done}

	go func() {
		defer close(done)

		worker := &remoteWorker{
			st:         m.st,
			dataRoot:   m.dataRoot,
			perms:      m.perms,
			remote:     remote,
			privateKey: m.privateKey,
			serverUUID: m.serverUUID,
			logs:       m.logs,
		}
		worker.run(workerCtx, trigger)
	}()
}

// Stop doesn't wait for workers: their in-flight step can be abandoned and
// resumed safely (see pullVersion).
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.workers) > 0 {
		slog.Info("sync manager stopping workers", "workers", len(m.workers))
	}

	for id, w := range m.workers {
		w.cancel()
		delete(m.workers, id)
	}
}

// ListRemoteMaps lists the maps id's remote shows this server, for the
// selective-sync picker. It uses a fresh Client, so it works for a remote
// without a running worker.
func (m *Manager) ListRemoteMaps(ctx context.Context, id uuid.UUID) ([]domain.MapRecord, error) {
	remote, err := m.st.GetSyncRemote(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get sync remote: %w", err)
	}

	client := NewClient(remote.BaseURL, m.serverUUID, m.privateKey)

	maps, err := client.ListMaps(ctx)
	if err != nil {
		return nil, fmt.Errorf("list remote maps: %w", err)
	}

	return maps, nil
}

// Trigger starts an immediate sync of id, or returns ErrRemoteNotRunning.
func (m *Manager) Trigger(id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	w, ok := m.workers[id]
	if !ok {
		return ErrRemoteNotRunning
	}

	select {
	case w.trigger <- struct{}{}:
		m.logs.logf(id, "sync manager: triggered immediate sync for remote %s (%s)", w.config.Name, id)
	default:
		// A trigger is already pending.
		m.logs.logf(id, "sync manager: trigger for remote %s (%s) already pending, ignoring", w.config.Name, id)
	}

	return nil
}
