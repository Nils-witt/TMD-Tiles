package store

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"nilswitt.dev/tmd-tiles/internal/events"
)

// AuditLogEntry is one recorded administrative action.
type AuditLogEntry struct {
	ID         int64     `json:"id" gorm:"column:id;primaryKey;autoIncrement"`
	OccurredAt time.Time `json:"occurredAt" gorm:"column:occurred_at;not null;default:now()"`
	Actor      string    `json:"actor" gorm:"column:actor;not null"`
	Action     string    `json:"action" gorm:"column:action;not null"`
	EntityType string    `json:"entityType" gorm:"column:entity_type;not null"`
	EntityID   string    `json:"entityId" gorm:"column:entity_id;not null;default:''"`
	Detail     string    `json:"detail" gorm:"column:detail;not null;default:''"`
}

// TableName implements the gorm.Tabler interface.
func (AuditLogEntry) TableName() string { return "audit_logs" }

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

// Scope applies f's set filters as WHERE conditions.
func (f AuditLogFilter) Scope() func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if f.Actor != "" {
			db = db.Where("actor = ?", f.Actor)
		}

		if f.Action != "" {
			db = db.Where("action = ?", f.Action)
		}

		if f.EntityType != "" {
			db = db.Where("entity_type = ?", f.EntityType)
		}

		if f.EntityID != "" {
			db = db.Where("entity_id = ?", f.EntityID)
		}

		if f.Since != nil {
			db = db.Where("occurred_at >= ?", *f.Since)
		}

		if f.Until != nil {
			db = db.Where("occurred_at <= ?", *f.Until)
		}

		return db
	}
}

// RecordAuditLog appends one entry. Callers log a failure rather than fail the
// request it describes (see auditlog.Record).
func (s *Store) RecordAuditLog(ctx context.Context, actor, action, entityType, entityID, detail string) error {
	e := AuditLogEntry{Actor: actor, Action: action, EntityType: entityType, EntityID: entityID, Detail: detail}

	if err := s.db.WithContext(ctx).Create(&e).Error; err != nil {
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
	res := s.db.WithContext(ctx).Where("occurred_at < ?", cutoff).Delete(&AuditLogEntry{})
	if res.Error != nil {
		return 0, fmt.Errorf("delete audit logs: %w", res.Error)
	}

	return res.RowsAffected, nil
}

// ListAuditLogs returns entries newest first. filter.Limit defaults to
// defaultAuditLogLimit and is capped at maxAuditLogLimit.
func (s *Store) ListAuditLogs(ctx context.Context, filter AuditLogFilter) ([]AuditLogEntry, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultAuditLogLimit
	}

	limit = min(limit, maxAuditLogLimit)

	entries := []AuditLogEntry{}

	err := s.db.WithContext(ctx).Scopes(filter.Scope()).
		Order("occurred_at DESC, id DESC").
		Limit(limit).
		Offset(max(filter.Offset, 0)).
		Find(&entries).Error
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}

	return entries, nil
}
