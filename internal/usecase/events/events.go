// Package events fans the change events (domain.Event) out to WebSocket
// clients. It is the in-process feed the handlers, the store's audit log and
// the sync workers publish to; like the rest of usecase it depends on domain
// only, so any layer can publish without an import cycle.
package events

import "nilswitt.dev/tmd-tiles/internal/domain"

// Publisher accepts change notices. Publish must never block the caller.
type Publisher interface {
	Publish(domain.Event)
}
