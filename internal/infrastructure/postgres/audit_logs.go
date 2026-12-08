package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"nilswitt.dev/tmd-tiles/internal/events"
)

// AuditLogEntry is one recorded administrative action.
type AuditLogEntry struct {
	ID         int64     `json:"id" db:"id"`
	OccurredAt time.Time `json:"occurredAt" db:"occurred_at"`
	Actor      string    `json:"actor" db:"actor"`
	Action     string    `json:"action" db:"action"`
	EntityType string    `json:"entityType" db:"entity_type"`
	EntityID   string    `json:"entityId" db:"entity_id"`
	Detail     string    `json:"detail" db:"detail"`
}

const (
	defaultAuditLogLimit = 100
	maxAuditLogLimit     = 500
)

// AuditLogFilter filters ListAuditLogs; its zero value matches every entry.
type AuditLogFilter struct {
	Actor      string
	Action     string
	EntityType string
	EntityID   string
	Since      *time.Time
	Until      *time.Time
	Limit      int
	Offset     int
}

// apply adds f's set filters to c.
func (f AuditLogFilter) apply(c *conds) {
	exact := []struct{ column, value string }{
		{"actor", f.Actor}, {"action", f.Action}, {"entity_type", f.EntityType}, {"entity_id", f.EntityID},
	}
	for _, e := range exact {
		if e.value != "" {
			c.add(e.column + " = " + c.arg(e.value))
		}
	}

	if f.Since != nil {
		c.add("occurred_at >= " + c.arg(*f.Since))
	}

	if f.Until != nil {
		c.add("occurred_at <= " + c.arg(*f.Until))
	}
}

// RecordAuditLog appends one entry. Callers log a failure rather than fail the
// request it describes (see auditlog.Record).
func (s *Store) RecordAuditLog(ctx context.Context, actor, action, entityType, entityID, detail string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO audit_logs (actor, action, entity_type, entity_id, detail) VALUES ($1, $2, $3, $4, $5)
	`, actor, action, entityType, entityID, detail)
	if err != nil {
		return fmt.Errorf("record audit log: %w", err)
	}

	return nil
}

// oidcSyncActor is the audit log actor of changes made by following the IdP,
// as opposed to a user's request.
const oidcSyncActor = "oidc-sync"

// recordAccountChange records a change to username's account that no
// handler's request made (an access token's claims followed: provisioning,
// group sync)
// and notifies admins' clients, like auditlog.Record does for handlers. A
// failure to persist is logged, not returned: the change already took effect.
func (s *Store) recordAccountChange(ctx context.Context, actor, action, username, detail string) {
	if err := s.RecordAuditLog(ctx, actor, action, events.EntityUser, username, detail); err != nil {
		slog.ErrorContext(ctx, "failed to record audit log",
			"actor", actor, "action", action, "entity_type", events.EntityUser, "entity_id", username, "error", err)
	} else {
		s.PublishEvent(events.Event{Type: events.TypeChange, Entity: events.EntityAuditLog, Action: events.ActionCreate})
	}

	s.PublishEvent(events.Event{Type: events.TypeChange, Entity: events.EntityUser, Action: action, ID: username})
}

// DeleteAuditLogsBefore deletes the entries that occurred before cutoff and
// returns how many it deleted.
func (s *Store) DeleteAuditLogsBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM audit_logs WHERE occurred_at < $1`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("delete audit logs: %w", err)
	}

	return tag.RowsAffected(), nil
}

// ListAuditLogs returns entries newest first. filter.Limit defaults to
// defaultAuditLogLimit and is capped at maxAuditLogLimit.
func (s *Store) ListAuditLogs(ctx context.Context, filter AuditLogFilter) ([]AuditLogEntry, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultAuditLogLimit
	}

	limit = min(limit, maxAuditLogLimit)

	var c conds

	filter.apply(&c)

	query := `SELECT id, occurred_at, actor, action, entity_type, entity_id, detail FROM audit_logs` + c.where() +
		` ORDER BY occurred_at DESC, id DESC LIMIT ` + c.arg(limit) + ` OFFSET ` + c.arg(max(filter.Offset, 0))

	entries, err := queryAll[AuditLogEntry](ctx, s.db, query, c.args...)
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}

	return entries, nil
}
