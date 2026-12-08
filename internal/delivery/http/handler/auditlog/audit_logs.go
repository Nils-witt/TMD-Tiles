// Package auditlog records audit log entries and change events for successful
// mutations.
package auditlog

import (
	"log/slog"
	"net/http"

	"nilswitt.dev/tmd-tiles/internal/auth"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/httputil"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// Record logs c as an audit entry for r's user and publishes it to WebSocket
// subscribers. A failure to persist is logged, never turned into an error for
// an action that already took effect, and the event is published regardless.
func Record(r *http.Request, st *postgres.Store, c Change) {
	actor := auth.UsernameFromContext(r.Context())

	if err := st.RecordAuditLog(r.Context(), actor, c.action, c.entity, c.entityID, c.detail); err != nil {
		slog.Error("failed to record audit log", "actor", actor, "action", c.action, "entity_type", c.entity, "entity_id", c.entityID, "error", err)
	} else {
		st.PublishEvent(events.Event{Type: events.TypeChange, Entity: events.EntityAuditLog, Action: events.ActionCreate})
	}

	st.PublishEvent(c.event())
}

// AuditLogsCollectionHandler serves GET /audit-logs (admin-only).
func AuditLogsCollectionHandler(st *postgres.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter, ok := auditLogFilterFromQuery(w, r)
		if !ok {
			return
		}

		entries, err := st.ListAuditLogs(r.Context(), filter)
		if err != nil {
			http.Error(w, "failed to list audit logs", http.StatusInternalServerError)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, entries)
	}
}

// auditLogFilterFromQuery answers 400 for an invalid timestamp or limit/offset.
func auditLogFilterFromQuery(w http.ResponseWriter, r *http.Request) (filter domain.AuditLogFilter, ok bool) {
	since, ok := httputil.QueryTimeParam(w, r, "since")
	if !ok {
		return domain.AuditLogFilter{}, false
	}

	until, ok := httputil.QueryTimeParam(w, r, "until")
	if !ok {
		return domain.AuditLogFilter{}, false
	}

	limit, ok := httputil.QueryIntParam(w, r, "limit")
	if !ok {
		return domain.AuditLogFilter{}, false
	}

	offset, ok := httputil.QueryIntParam(w, r, "offset")
	if !ok {
		return domain.AuditLogFilter{}, false
	}

	return domain.AuditLogFilter{
		Actor:      r.URL.Query().Get("actor"),
		Action:     r.URL.Query().Get("action"),
		EntityType: r.URL.Query().Get("entityType"),
		EntityID:   r.URL.Query().Get("entityId"),
		Since:      since,
		Until:      until,
		Limit:      limit,
		Offset:     offset,
	}, true
}
