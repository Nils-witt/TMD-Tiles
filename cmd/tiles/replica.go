package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/instance"
	"nilswitt.dev/tmd-kit/logout"
	"nilswitt.dev/tmd-kit/replica"

	"nilswitt.dev/tmd-tiles/internal/config"
	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/addresssync"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/sync"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilereplica"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

// unseenTables are those whose changes a cache doesn't tell its clients of:
// no map shows them, and the sync remotes' status changes all the time.
var unseenTables = []string{
	postgres.TableAuditLogs, postgres.TableSyncRemotes, postgres.TableAddressSyncStates, postgres.TableLogouts, postgres.TableMapArchives,
}

// replication is this server's part in a stack with read-only caches.
type replication struct {
	node     *instance.Node
	recorder tilereplica.Recorder
	// files gets a cache its tiles; nil elsewhere.
	files *tilereplica.Sync

	st  *postgres.Store
	hub *events.Hub
	// logouts is set before the node runs.
	logouts *logout.Service
}

// openReplication prepares the migrated database for this server's instance
// role. Call it before anything writes.
func openReplication(ctx context.Context, cfg *config.Config, st *postgres.Store, hub *events.Hub) (*replication, error) {
	schema, err := st.SchemaVersion(ctx)
	if err != nil {
		return nil, err
	}

	r := &replication{st: st, hub: hub, recorder: tilereplica.Recorder{Index: st, DataRoot: cfg.DataRoot}}

	if cfg.Instance.ReadOnly() {
		st.SetReadOnly()

		r.files = tilereplica.NewSync(tilereplica.SyncDeps{
			Index: st, DataRoot: cfg.DataRoot, Perms: cfg.Archives.Perms(),
			Remotes: r.remotes, HasData: r.hasData, MinRate: cfg.ReplicaFilesMinRate * 1024,
		})
	}

	r.node, err = instance.Open(ctx, st.Pool(), cfg.Instance, instance.Options{
		Service: discoveryServiceName, Schema: schema, Tables: postgres.ReplicaTables(),
		URL:         func(in *replica.Instance) string { return in.TilesURL },
		OnCommitted: r.committed, Files: r.open,
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // says what failed
	}

	return r, nil
}

func (r *replication) open(ctx context.Context, digest string) (io.ReadSeekCloser, error) {
	if r.files != nil {
		return r.files.Open(ctx, digest)
	}

	return r.recorder.Open(ctx, digest)
}

func (r *replication) remotes(ctx context.Context) ([]tilereplica.Remote, error) {
	list, err := r.node.Remotes(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // names the instance
	}

	out := make([]tilereplica.Remote, 0, len(list))
	for _, in := range list {
		out = append(out, tilereplica.Remote{Name: in.Name, Download: in.Client.Download})
	}

	return out, nil
}

func (r *replication) hasData(ctx context.Context) bool {
	st, ok := r.node.StatusFields(ctx).(replica.Status)
	return ok && st.Epoch != ""
}

// committed brings what a cache keeps in memory, and its clients, up to date
// with the changes that arrived in its database.
func (r *replication) committed(ctx context.Context, tables []string) {
	r.st.ClearCaches()

	if slices.Contains(tables, postgres.TableLogouts) {
		if err := r.logouts.Load(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "applying replicated logouts failed", "error", err)
		}
	}

	if slices.Contains(tables, postgres.TableMapVersions) || slices.Contains(tables, postgres.TableMapArchives) {
		r.files.Wake()
	}

	if slices.ContainsFunc(tables, func(t string) bool { return !slices.Contains(unseenTables, t) }) {
		// The log says which tables changed, not which maps.
		r.hub.Publish(domain.Event{Type: domain.TypeResync})
	}
}

// startBackground starts what changes data on its own, depending on the role:
// a cache only follows the cloud. It returns the client of the address
// server, or nil without one.
func startBackground(
	ctx context.Context, cfg *config.Config, r *replication, syncManager *sync.Manager, serverUUID uuid.UUID,
) *addresssync.Client {
	go r.node.Run(ctx)

	if r.node.ReadOnly() {
		slog.InfoContext(ctx, "this is a read-only cache", "cloud", cfg.Instance.CloudURL)

		go r.files.Run(ctx)

		return newAddressClient(cfg.Address)
	}

	if cfg.Instance.Role == instance.RoleCloud {
		go r.recorder.Run(ctx)
	}

	go func() {
		if err := tilearchive.EnsureTileIndexes(cfg.DataRoot, cfg.Archives.Perms()); err != nil {
			slog.ErrorContext(ctx, "failed to backfill tile indexes", "error", err)
		}
	}()

	go func() {
		if err := handler.BackfillMapVersionBounds(ctx, r.st, cfg.DataRoot); err != nil && !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, "failed to backfill map version bounds", "error", err)
		}
	}()

	go pruneAuditLogs(ctx, r.st, cfg.AuditLogRetention)
	go sweepUploads(ctx, r.st, cfg.DataRoot)
	go syncManager.Start(ctx)

	startUserEvents(ctx, cfg.Logout.AMQPURL, r.st, cfg.InstanceName)

	return startAddressSync(ctx, cfg.Address, r.st, r.hub, serverUUID)
}
