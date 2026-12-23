package events

import (
	"context"
	"errors"
	"testing"
	"time"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

const testTimeout = 2 * time.Second

func next(t *testing.T, s *Subscription) domain.Event {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	ev, err := s.Next(ctx)
	if err != nil {
		t.Fatalf("Next: %v", err)
	}

	return ev
}

func TestHubFansOutToEverySubscriber(t *testing.T) {
	t.Parallel()

	h := NewHub()
	a, b := h.Subscribe(nil), h.Subscribe(nil)

	defer a.Close()
	defer b.Close()

	h.Publish(domain.Event{Entity: domain.EntityMap, Action: "update", ID: "m1"})

	for _, s := range []*Subscription{a, b} {
		ev := next(t, s)
		if ev.Type != domain.TypeChange || ev.Entity != domain.EntityMap || ev.ID != "m1" {
			t.Errorf("got %+v, want a %s %s event for m1", ev, domain.TypeChange, domain.EntityMap)
		}
	}
}

func TestSubscriptionFilterSkipsRejectedEvents(t *testing.T) {
	t.Parallel()

	h := NewHub()
	s := h.Subscribe(func(_ context.Context, ev domain.Event) bool { return ev.ID == "wanted" })

	defer s.Close()

	h.Publish(domain.Event{ID: "other"})
	h.Publish(domain.Event{ID: "wanted"})

	if ev := next(t, s); ev.ID != "wanted" {
		t.Errorf("got %+v, want the wanted event", ev)
	}
}

func TestSlowSubscriberGetsResync(t *testing.T) {
	t.Parallel()

	h := NewHub()
	s := h.Subscribe(nil)

	defer s.Close()

	for range subscriberBuffer + 1 {
		h.Publish(domain.Event{ID: "x"})
	}

	if ev := next(t, s); ev.Type != domain.TypeResync {
		t.Fatalf("got %+v, want a resync", ev)
	}

	// The queued events were discarded, so the next publish is what arrives.
	h.Publish(domain.Event{ID: "after"})

	if ev := next(t, s); ev.ID != "after" {
		t.Errorf("got %+v, want the post-resync event", ev)
	}
}

func TestClosedSubscriptionStopsReceiving(t *testing.T) {
	t.Parallel()

	h := NewHub()
	s := h.Subscribe(nil)
	s.Close()
	s.Close() // idempotent

	h.Publish(domain.Event{ID: "x"})

	if _, err := s.Next(context.Background()); !errors.Is(err, ErrClosed) {
		t.Errorf("Next error = %v, want ErrClosed", err)
	}
}

func TestHubCloseClosesSubscriptions(t *testing.T) {
	t.Parallel()

	h := NewHub()
	s := h.Subscribe(nil)

	h.Close()
	h.Close() // idempotent

	if _, err := s.Next(context.Background()); !errors.Is(err, ErrClosed) {
		t.Errorf("Next error = %v, want ErrClosed", err)
	}

	late := h.Subscribe(nil)
	if _, err := late.Next(context.Background()); !errors.Is(err, ErrClosed) {
		t.Errorf("Next error after Close = %v, want ErrClosed", err)
	}

	s.Close()
	late.Close()
}

func TestNextHonorsContext(t *testing.T) {
	t.Parallel()

	s := NewHub().Subscribe(nil)

	defer s.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := s.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Next error = %v, want context.Canceled", err)
	}
}

func TestDisconnectUserClosesOnlyThatUsersSubscriptions(t *testing.T) {
	t.Parallel()

	h := NewHub()
	alice := h.SubscribeUser("alice", nil)
	aliceAgain := h.SubscribeUser("alice", nil)
	bob := h.SubscribeUser("bob", nil)
	anonymous := h.Subscribe(nil)

	defer bob.Close()
	defer anonymous.Close()

	if got := h.DisconnectUser("alice"); got != 2 {
		t.Fatalf("DisconnectUser = %d, want 2", got)
	}

	for _, s := range []*Subscription{alice, aliceAgain} {
		if _, err := s.Next(t.Context()); !errors.Is(err, ErrSignedOut) {
			t.Errorf("Next = %v, want ErrSignedOut", err)
		}
	}

	if h.Subscribers() != 2 {
		t.Errorf("Subscribers = %d, want 2", h.Subscribers())
	}

	if h.DisconnectUser("") != 0 {
		t.Error("DisconnectUser(\"\") closed anonymous subscriptions")
	}

	h.Publish(domain.Event{Entity: domain.EntityMap})

	if _, err := bob.Next(t.Context()); err != nil {
		t.Errorf("bob's subscription: %v", err)
	}
}

func TestPublishedResyncPassesFilters(t *testing.T) {
	t.Parallel()

	h := NewHub()
	s := h.Subscribe(func(context.Context, domain.Event) bool { return false })

	defer s.Close()

	h.Publish(domain.Event{Type: domain.TypeResync})

	if ev := next(t, s); ev.Type != domain.TypeResync {
		t.Errorf("got %+v, want a resync", ev)
	}
}
