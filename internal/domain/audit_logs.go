package domain

import "time"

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
