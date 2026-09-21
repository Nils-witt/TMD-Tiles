package events

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

// subscriberBuffer is how many undelivered events one subscriber may have
// queued before it's told to resync instead.
const subscriberBuffer = 64

// ErrClosed is returned by Subscription.Next once the subscription or its
// hub has been closed.
var ErrClosed = errors.New("events: subscription closed")

// Hub fans published events out to its subscribers. Publishing never blocks:
// a subscriber that can't keep up loses its queued events and is sent a
// single resync notice instead. The zero value is not usable; construct via
// NewHub.
type Hub struct {
	mu     sync.RWMutex
	subs   map[*Subscription]struct{}
	closed bool
}

// NewHub returns an empty Hub.
func NewHub() *Hub {
	return &Hub{subs: make(map[*Subscription]struct{})}
}

// Publish queues ev for every subscriber. An unset Type defaults to
// TypeChange.
func (h *Hub) Publish(ev Event) {
	if ev.Type == "" {
		ev.Type = TypeChange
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

// Subscribe registers a subscriber. filter, if non-nil, is evaluated by
// Subscription.Next on the subscriber's own goroutine (never on the
// publisher's), so it may do slow work such as permission lookups. Callers
// must Close the subscription.
func (h *Hub) Subscribe(filter func(context.Context, Event) bool) *Subscription {
	s := &Subscription{
		hub:    h,
		filter: filter,
		ch:     make(chan Event, subscriberBuffer),
		done:   make(chan struct{}),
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

// Subscribers returns how many subscriptions are currently registered.
func (h *Hub) Subscribers() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.subs)
}

// Close closes every subscription, and any later Subscribe returns an
// already-closed one. It is safe to call more than once.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.closed = true

	for s := range h.subs {
		s.closeOnce.Do(func() { close(s.done) })
		delete(h.subs, s)
	}
}

func (h *Hub) remove(s *Subscription) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.subs, s)
}

// Subscription is one subscriber's view of a Hub.
type Subscription struct {
	hub    *Hub
	filter func(context.Context, Event) bool
	ch     chan Event
	done   chan struct{}
	resync atomic.Bool

	closeOnce sync.Once
}

// Next blocks until the next event this subscriber should see, a resync
// notice, ctx's cancellation, or the subscription closing (ErrClosed). The
// resync flag is only checked between events, which is enough: the queue can
// only overflow while the subscriber isn't waiting in here for an event.
func (s *Subscription) Next(ctx context.Context) (Event, error) {
	for {
		if s.resync.CompareAndSwap(true, false) {
			s.drain()

			return Event{Type: TypeResync}, nil
		}

		select {
		case ev := <-s.ch:
			if s.filter == nil || s.filter(ctx, ev) {
				return ev, nil
			}
		case <-s.done:
			return Event{}, ErrClosed
		case <-ctx.Done():
			return Event{}, ctx.Err()
		}
	}
}

// drain discards queued events: a resync notice makes them redundant.
func (s *Subscription) drain() {
	for {
		select {
		case <-s.ch:
		default:
			return
		}
	}
}

// Close unsubscribes. It is safe to call more than once.
func (s *Subscription) Close() {
	s.hub.remove(s)
	s.closeOnce.Do(func() { close(s.done) })
}
