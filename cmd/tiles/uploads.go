package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/handler"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/uploadparts"
)

// uploadSweepInterval is how often expired uploads are deleted: an upload's
// data outlives its 24 hours by at most this long.
const uploadSweepInterval = 15 * time.Minute

// uploadSessionStore is what the sweeper needs of postgres.Store.
type uploadSessionStore interface {
	DeleteExpiredUploadSessions(ctx context.Context) ([]uuid.UUID, error)
	UploadSessionIDs(ctx context.Context) (map[uuid.UUID]bool, error)
}

// sweepUploads runs sweepUploadsOnce at once and then every
// uploadSweepInterval, until ctx ends. Instances sharing a database each
// sweep, which is harmless: each removes the files in its own data root.
func sweepUploads(ctx context.Context, st uploadSessionStore, dataRoot string) {
	ticker := time.NewTicker(uploadSweepInterval)
	defer ticker.Stop()

	for {
		sweepUploadsOnce(ctx, st, dataRoot, time.Now())

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// sweepUploadsOnce deletes the upload sessions past their expiry with their
// part files, then any part file without a session (left by a crash, or by
// another instance's sweep), then the staging directories that a stopped
// server left behind.
func sweepUploadsOnce(ctx context.Context, st uploadSessionStore, dataRoot string, now time.Time) {
	expired, err := st.DeleteExpiredUploadSessions(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "failed to delete expired upload sessions", "error", err)
	}

	for _, id := range expired {
		if err := uploadparts.Remove(dataRoot, id); err != nil {
			slog.ErrorContext(ctx, "failed to remove expired upload part file", "upload_id", id, "error", err)
		}
	}

	if len(expired) > 0 {
		slog.InfoContext(ctx, "deleted expired upload sessions", "count", len(expired))
	}

	orphans, err := uploadparts.RemoveOrphans(dataRoot, func() (map[uuid.UUID]bool, error) {
		return st.UploadSessionIDs(ctx)
	})
	if err != nil {
		slog.ErrorContext(ctx, "failed to remove orphaned upload part files", "error", err)
	}

	if orphans > 0 {
		slog.InfoContext(ctx, "removed orphaned upload part files", "count", orphans)
	}

	staging, err := tilearchive.RemoveStaleStaging(dataRoot, now.Add(-handler.UploadSessionTTL))
	if err != nil {
		slog.ErrorContext(ctx, "failed to remove stale upload staging", "error", err)
	}

	if staging > 0 {
		slog.InfoContext(ctx, "removed stale upload staging", "count", staging)
	}
}
