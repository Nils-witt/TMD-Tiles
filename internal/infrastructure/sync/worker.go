package sync

import (
	"context"
	"crypto/rsa"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
)

// defaultPollInterval keeps a worker from busy-looping if the interval is
// somehow non-positive.
const defaultPollInterval = 5 * time.Minute

// remoteWorker is the long-running loop for one remote. Each pass gets a fresh
// remoteSyncer with its own Client.
type remoteWorker struct {
	st         *postgres.Store
	dataRoot   string
	perms      tilearchive.ArchivePerms
	remote     domain.SyncRemote
	privateKey *rsa.PrivateKey
	serverUUID uuid.UUID
	logs       *LogStore
}

// run syncs immediately, then every PollIntervalSec or whenever trigger fires:
// from Manager.Trigger or from runListener, which forwards the remote's pushed
// changes so they usually arrive well before the next poll. Outcomes go to
// SetSyncRemoteStatus and logs.
func (w *remoteWorker) run(ctx context.Context, trigger chan struct{}) {
	interval := time.Duration(w.remote.PollIntervalSec) * time.Second
	if interval <= 0 {
		interval = defaultPollInterval
	}

	w.logf("worker started, polling every %s", interval)

	var wg sync.WaitGroup

	wg.Go(func() {
		runListener(ctx, w.newClient(), w.remote.ID, w.remote.Name, trigger, w.logs)
	})
	defer wg.Wait()

	w.runOnce(ctx)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			w.logf("worker stopped")
			return
		case <-ticker.C:
			w.runOnce(ctx)
		case <-trigger:
			w.logf("running triggered sync")
			w.runOnce(ctx)
		}
	}
}

// runOnce logs errors instead of returning them: the next tick retries.
func (w *remoteWorker) runOnce(ctx context.Context) {
	start := time.Now()
	status, errMsg := "ok", ""

	w.logf("starting sync pass")

	syncer := &remoteSyncer{
		st:       w.st,
		dataRoot: w.dataRoot,
		perms:    w.perms,
		client:   w.newClient(),
		remote:   w.remote,
		// Manager.reconcile made sure this account exists.
		actor: domain.SyncUsername,
		logs:  w.logs,
	}

	if err := syncer.syncOnce(ctx); err != nil {
		status, errMsg = "error", err.Error()
		w.errf("sync pass failed after %s: %v", time.Since(start).Round(time.Millisecond), err)
	} else {
		w.logf("sync pass complete in %s", time.Since(start).Round(time.Millisecond))
	}

	if err := w.st.SetSyncRemoteStatus(ctx, w.remote.ID, status, errMsg, time.Now()); err != nil {
		w.errf("record status: %v", err)
	}
}

func (w *remoteWorker) newClient() *Client {
	return NewClient(w.remote.BaseURL, w.serverUUID, w.privateKey)
}

// logf records an info entry prefixed with the remote's name and id.
func (w *remoteWorker) logf(format string, args ...any) {
	w.logs.logf(w.remote.ID, "sync remote %s (%s): %s", w.remote.Name, w.remote.ID, fmt.Sprintf(format, args...))
}

// errf records an error entry prefixed with the remote's name and id.
func (w *remoteWorker) errf(format string, args ...any) {
	w.logs.errf(w.remote.ID, "sync remote %s (%s): %s", w.remote.Name, w.remote.ID, fmt.Sprintf(format, args...))
}
