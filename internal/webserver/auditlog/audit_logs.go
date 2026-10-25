// Package auditlog records audit log entries and change events for successful
// mutations.
package auditlog

import (
	"log"
	"net/http"

	"nilswitt.dev/tileserve-go/internal/auth"
	"nilswitt.dev/tileserve-go/internal/events"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/store"
)

// Record logs c as an audit entry for r's user and publishes it to WebSocket
// subscribers. A failure to persist is logged, never turned into an error for
// an action that already took effect, and the event is published regardless.
func Record(r *http.Request, st *store.Store, c Change) {
	actor := auth.UsernameFromContext(r.Context())

	if err := st.RecordAuditLog(r.Context(), actor, c.action, c.entity, c.entityID, c.detail); err != nil {
		// %q escapes newlines, so attacker-influenced names can't forge log
		// lines.
		log.Printf("record audit log (actor=%q action=%s entityType=%s entityId=%q): %v", actor, c.action, c.entity, c.entityID, err)
	} else {
		st.PublishEvent(events.Event{Type: events.TypeChange, Entity: events.EntityAuditLog, Action: events.ActionCreate})
	}

	st.PublishEvent(c.event())
}

// AuditLogsCollectionHandler serves GET /audit-logs (admin-only).
func AuditLogsCollectionHandler(st *store.Store) http.HandlerFunc {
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
func auditLogFilterFromQuery(w http.ResponseWriter, r *http.Request) (filter store.AuditLogFilter, ok bool) {
	since, ok := httputil.QueryTimeParam(w, r, "since")
	if !ok {
		return store.AuditLogFilter{}, false
	}

	until, ok := httputil.QueryTimeParam(w, r, "until")
	if !ok {
		return store.AuditLogFilter{}, false
	}

	limit, ok := httputil.QueryIntParam(w, r, "limit")
	if !ok {
		return store.AuditLogFilter{}, false
	}

	offset, ok := httputil.QueryIntParam(w, r, "offset")
	if !ok {
		return store.AuditLogFilter{}, false
	}

	return store.AuditLogFilter{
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
