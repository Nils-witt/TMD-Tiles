package main

import (
	"context"
	"log/slog"
	"time"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// auditLogPruneInterval is how often audit log entries past their retention
// are deleted.
const auditLogPruneInterval = 24 * time.Hour

// pruneAuditLogs deletes audit log entries older than retention at once and
// then every auditLogPruneInterval, until ctx ends. A retention of 0 keeps
// them forever. Instances sharing a database each prune, which is harmless.
func pruneAuditLogs(ctx context.Context, st *postgres.Store, retention time.Duration) {
	if retention == 0 {
		return
	}

	ticker := time.NewTicker(auditLogPruneInterval)
	defer ticker.Stop()

	for {
		deleted, err := st.DeleteAuditLogsBefore(ctx, time.Now().Add(-retention))

		switch {
		case err != nil:
			slog.ErrorContext(ctx, "failed to delete expired audit log entries", "error", err)
		case deleted > 0:
			slog.InfoContext(ctx, "deleted expired audit log entries", "count", deleted, "retention", retention)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
