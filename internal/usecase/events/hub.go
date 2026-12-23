package events

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

// subscriberBuffer is how many undelivered events one subscriber may have
// queued before it's told to resync instead.
const subscriberBuffer = 64

// ErrClosed is returned by Subscription.Next once the subscription or its
// hub has been closed.
var ErrClosed = errors.New("events: subscription closed")

// ErrSignedOut is returned by Subscription.Next once Hub.DisconnectUser
// closed the subscription because its user signed out.
var ErrSignedOut = errors.New("events: user signed out")

// Hub fans events out to subscribers without ever blocking the publisher: a
// subscriber that can't keep up loses its queued events and gets a single
// resync notice instead. Construct it with NewHub.
type Hub struct {
	mu     sync.RWMutex
	subs   map[*Subscription]struct{}
	closed bool
}

// NewHub returns an empty Hub.
func NewHub() *Hub {
	return &Hub{subs: make(map[*Subscription]struct{})}
}

// Publish defaults an unset Type to TypeChange. A TypeResync goes to every
// subscriber, past the filters.
func (h *Hub) Publish(ev domain.Event) {
	if ev.Type == "" {
		ev.Type = domain.TypeChange
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for s := range h.subs {
		select {
		case s.ch <- ev:
		default:
			s.resync.Store(true)
		}
	}
}

// Subscribe registers a subscriber, which must be closed. filter runs in
// Subscription.Next on the subscriber's goroutine, so it may do slow work such
// as permission lookups.
func (h *Hub) Subscribe(filter func(context.Context, domain.Event) bool) *Subscription {
	return h.SubscribeUser("", filter)
}

// SubscribeUser is Subscribe for a subscriber acting as username, which
// DisconnectUser can close.
func (h *Hub) SubscribeUser(username string, filter func(context.Context, domain.Event) bool) *Subscription {
	s := &Subscription{
		hub:      h,
		username: username,
		filter:   filter,
		ch:       make(chan domain.Event, subscriberBuffer),
		done:     make(chan struct{}),
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		s.closeOnce.Do(func() { close(s.done) })

		return s
	}

	h.subs[s] = struct{}{}

	return s
}

// Subscribers returns the number of open subscriptions.
func (h *Hub) Subscribers() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.subs)
}

// Close closes every subscription, and later Subscribe calls return closed
// ones. It is idempotent.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.closed = true

	for s := range h.subs {
		s.closeOnce.Do(func() { close(s.done) })
		delete(h.subs, s)
	}
}

// DisconnectUser closes the subscriptions of username, whose Next then
// returns ErrSignedOut, and returns how many it closed.
func (h *Hub) DisconnectUser(username string) int {
	if username == "" {
		return 0
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	closed := 0

	for s := range h.subs {
		if s.username != username {
			continue
		}

		s.signedOut.Store(true)
		s.closeOnce.Do(func() { close(s.done) })
		delete(h.subs, s)

		closed++
	}

	return closed
}

func (h *Hub) remove(s *Subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.subs, s)
}

// Subscription is one subscriber's view of a Hub.
type Subscription struct {
	hub       *Hub
	username  string
	filter    func(context.Context, domain.Event) bool
	ch        chan domain.Event
	done      chan struct{}
	resync    atomic.Bool
	signedOut atomic.Bool

	closeOnce sync.Once
}

// Next blocks until an event, a resync notice, ctx's cancellation or ErrClosed.
// Checking the resync flag between events is enough, since the queue can only
// overflow while the subscriber isn't waiting here.
func (s *Subscription) Next(ctx context.Context) (domain.Event, error) {
	for {
		if s.resync.CompareAndSwap(true, false) {
			s.drain()

			return domain.Event{Type: domain.TypeResync}, nil
		}

		select {
		case ev := <-s.ch:
			// A published resync names nothing, so everybody may have it.
			if ev.Type == domain.TypeResync || s.filter == nil || s.filter(ctx, ev) {
				return ev, nil
			}
		case <-s.done:
			if s.signedOut.Load() {
				return domain.Event{}, ErrSignedOut
			}

			return domain.Event{}, ErrClosed
		case <-ctx.Done():
			return domain.Event{}, ctx.Err()
		}
	}
}

func (s *Subscription) drain() {
	for {
		select {
		case <-s.ch:
		default:
			return
		}
	}
}

// Close unsubscribes. It is idempotent.
func (s *Subscription) Close() {
	s.hub.remove(s)
	s.closeOnce.Do(func() { close(s.done) })
}
