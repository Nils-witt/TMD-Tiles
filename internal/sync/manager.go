package sync

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/store"
	"nilswitt.dev/tileserve-go/internal/tilearchive"
)

// reconcileInterval is how often Manager re-reads sync_remotes and
// starts/stops/restarts worker goroutines to match. There's no
// config-change push mechanism to build on, so a small poll-and-diff
// reconciler is the simplest correct approach.
const reconcileInterval = 30 * time.Second

// ErrRemoteNotRunning is returned by Trigger when id has no active worker
// (it doesn't exist, or is disabled).
var ErrRemoteNotRunning = errors.New("sync remote is not currently running")

// runningWorker tracks one remote's active sync goroutine so Manager can
// stop or restart it when its configuration changes.
type runningWorker struct {
	cancel  context.CancelFunc
	trigger chan struct{}
	config  store.SyncRemote
	done    chan struct{} // closed when the worker goroutine returns
}

// Manager starts, stops, and restarts one background sync worker
// (see runRemote) per enabled sync_remotes row, keeping them in sync with
// the database via a periodic reconciler loop (see Start). Every worker
// authenticates using the same privateKey and serverUUID — this server's own
// persistent key pair (see internal/serverkey) and persistent identity (see
// internal/serverid) — rather than a key pair or identity per remote.
// The zero value is not usable; construct via NewManager.
type Manager struct {
	st         *store.Store
	dataRoot   string
	perms      tilearchive.ArchivePerms
	privateKey *rsa.PrivateKey
	serverUUID uuid.UUID
	logs       *LogStore

	mu      sync.Mutex
	workers map[uuid.UUID]*runningWorker

	// reconcileMu serializes reconcile: the periodic loop in Start and any
	// on-demand call from Reconcile must never run concurrently, since a
	// worker's id is only added to workers by the reconcile call that
	// started it — two overlapping calls could both decide the same new
	// remote needs a worker and start it twice, leaking one goroutine
	// untracked.
	reconcileMu sync.Mutex
}

// NewManager returns a Manager for dataRoot, storing pulled version archives
// with perms, backed by st, signing every
// outbound sync request with privateKey (see
// internal/serverkey.LoadPrivateKey) and naming serverUUID (see
// internal/serverid.EnsureServerUUID) as its JWT `kid` — the same identity
// for every remote, since it's this server's own persistent identity, not a
// per-remote one.
func NewManager(st *store.Store, dataRoot string, perms tilearchive.ArchivePerms, privateKey *rsa.PrivateKey, serverUUID uuid.UUID) *Manager {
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

// Logs returns id's recent sync activity log, oldest first, for the admin
// UI's log view. An id with no worker (never existed, or never run) simply
// has no entries yet.
func (m *Manager) Logs(id uuid.UUID) []store.SyncLogEntry {
	return m.logs.Logs(id)
}

// Start runs the reconciler loop until ctx is canceled, blocking — call it
// in its own goroutine. On return (ctx canceled), every worker it started
// has already been stopped via Stop-equivalent cleanup.
func (m *Manager) Start(ctx context.Context) {
	log.Printf("sync manager: starting, reconciling every %s", reconcileInterval)

	m.reconcile(ctx)

	ticker := time.NewTicker(reconcileInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			m.Stop()
			log.Printf("sync manager: stopped")

			return
		case <-ticker.C:
			m.reconcile(ctx)
		}
	}
}

// Reconcile immediately re-reads sync_remotes and starts/stops/restarts
// worker goroutines to match — the same work the periodic reconciler (see
// Start) already does every reconcileInterval. Callers use it right after
// creating a new sync remote so its worker starts right away — which
// itself begins with an immediate sync pass, see runRemote — instead of
// waiting up to reconcileInterval for the next scheduled reconcile. ctx
// bounds only this call's own database reads; a worker it starts runs
// independently of ctx (see startWorkerLocked), so it's safe to call with a
// request-scoped context that may be canceled once the caller returns.
func (m *Manager) Reconcile(ctx context.Context) {
	m.reconcile(ctx)
}

// reconcile re-reads sync_remotes and starts/stops/restarts worker
// goroutines to match: a new enabled remote starts, a removed or disabled
// one stops, and one whose connection details or interval changed restarts
// with the new configuration. Serialized by reconcileMu so the periodic
// loop and an on-demand Reconcile call can never run at once.
func (m *Manager) reconcile(ctx context.Context) {
	m.reconcileMu.Lock()
	defer m.reconcileMu.Unlock()

	remotes, err := m.st.ListSyncRemotes(ctx)
	if err != nil {
		log.Printf("sync manager: ERROR: list remotes: %v", err)
		return
	}

	// Sync is "in use" the moment at least one remote is configured —
	// ensure its fixed owner account (see store.SyncUsername) exists before
	// any worker below can start a sync pass that needs it. Idempotent, so
	// running it again on every tick costs nothing once the row exists.
	if len(remotes) > 0 {
		if err := m.st.EnsureSyncUser(ctx); err != nil {
			log.Printf("sync manager: ERROR: ensure sync user: %v", err)
			return
		}
	}

	desired := make(map[uuid.UUID]store.SyncRemote, len(remotes))

	for _, r := range remotes {
		if r.Enabled {
			desired[r.ID] = r
		}
	}

	m.mu.Lock()

	var stopped []*runningWorker

	restart := make(map[uuid.UUID]store.SyncRemote)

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

	// Wait for every canceled worker to fully exit before starting its
	// replacement. cancel() only takes effect the next time the worker
	// checks its context, so without this a restarted remote could briefly
	// have its old and new workers both mid-sync, racing on the same
	// on-disk map directories.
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

// configChanged reports whether a running worker needs to be restarted
// because its connection details, poll interval, or selective-sync policy
// changed. The map selection itself (sync_remote_maps) doesn't need to be
// listed here — it's read fresh from the store on every sync pass (see
// mapsForRemote), not captured in the worker's remote snapshot.
func configChanged(running, current store.SyncRemote) bool {
	return running.BaseURL != current.BaseURL ||
		running.PollIntervalSec != current.PollIntervalSec ||
		running.SyncAllMaps != current.SyncAllMaps ||
		running.SyncNewMaps != current.SyncNewMaps ||
		running.SyncGeoObjects != current.SyncGeoObjects
}

// startWorkerLocked starts a worker goroutine for remote. Callers must hold
// m.mu. The worker's context is rooted independently of whatever ctx
// started this reconcile pass (which may be short-lived, e.g. an HTTP
// request via Reconcile) — its lifetime is governed solely by cancel,
// invoked by Stop and by reconcile itself when the remote is later removed,
// disabled, or reconfigured.
func (m *Manager) startWorkerLocked(remote store.SyncRemote) {
	workerCtx, cancel := context.WithCancel(context.Background())
	trigger := make(chan struct{}, 1)
	done := make(chan struct{})

	m.workers[remote.ID] = &runningWorker{cancel: cancel, trigger: trigger, config: remote, done: done}

	go func() {
		defer close(done)

		runRemote(workerCtx, m.st, m.dataRoot, m.perms, remote, m.privateKey, m.serverUUID, trigger, m.logs)
	}()
}

// Stop cancels every running worker. It does not wait for them to exit —
// each worker's in-flight step (at most one archive download/extraction) is
// designed to be safely abandoned and resumed on next start, per
// pullVersion's crash-safe ordering.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.workers) > 0 {
		log.Printf("sync manager: stopping %d running worker(s)", len(m.workers))
	}

	for id, w := range m.workers {
		w.cancel()
		delete(m.workers, id)
	}
}

// ListRemoteMaps fetches the live list of maps visible to id's configured
// API key on its remote instance, for the admin UI's selective-sync map
// picker. It builds a short-lived Client directly from the stored
// configuration rather than reusing a running worker, so it works
// regardless of whether id currently has one (e.g. a disabled remote, or
// one between poll ticks).
func (m *Manager) ListRemoteMaps(ctx context.Context, id uuid.UUID) ([]store.MapRecord, error) {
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

// Trigger asks the running worker for id to start an immediate sync,
// outside its regular poll interval. It returns ErrRemoteNotRunning if no
// worker is currently running for id (it doesn't exist, or is disabled).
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
		// A trigger is already pending; no need to queue another.
		m.logs.logf(id, "sync manager: trigger for remote %s (%s) already pending, ignoring", w.config.Name, id)
	}

	return nil
}
