// Package events fans entity-change notices out to WebSocket clients. It
// depends on neither store nor webserver, so both can publish without an import
// cycle.
package events

import "nilswitt.dev/tmd-tiles/internal/domain"

// Publisher accepts change notices. Publish must never block the caller.
type Publisher interface {
	Publish(domain.Event)
}
