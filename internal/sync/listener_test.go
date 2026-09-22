package sync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/events"
)

func TestRunListenerTriggersOnRelevantEvents(t *testing.T) {
	t.Parallel()

	key := testKeyPair(t)
	keyID := uuid.New()

	script := []events.Event{
		{Type: events.TypeChange, Entity: events.EntityUser, Action: "create"},          // irrelevant: not mirrored by sync
		{Type: events.TypeChange, Entity: events.EntityMap, Action: "update", ID: "m1"}, // relevant
		{Type: events.TypeResync}, // relevant: treated as "sync now"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", requireAPIKeyJWT(t, keyID, key, func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()

		for _, ev := range script {
			if err := wsjson.Write(r.Context(), c, ev); err != nil {
				return
			}
		}

		<-r.Context().Done()
	}))

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(srv.URL, keyID, key)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	trigger := make(chan struct{}, 10)
	logs := newLogStore()

	go runListener(ctx, client, uuid.New(), "test-remote", trigger, logs)

	// The map-update and resync events should each trigger exactly one
	// signal; the user event should not trigger any.
	for i := range 2 {
		select {
		case <-trigger:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for trigger #%d", i+1)
		}
	}

	select {
	case <-trigger:
		t.Fatal("received an unexpected extra trigger; the irrelevant event should not have signaled")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestRunListenerReconnectsAndKeepsTriggering(t *testing.T) {
	t.Parallel()

	key := testKeyPair(t)
	keyID := uuid.New()

	var (
		mu    sync.Mutex
		conns int
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", requireAPIKeyJWT(t, keyID, key, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		conns++
		n := conns
		mu.Unlock()

		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()

		if n == 1 {
			// First connection: drop immediately without sending anything,
			// forcing runListener to reconnect.
			_ = c.Close(websocket.StatusNormalClosure, "")
			return
		}

		// Second connection: send one relevant event, then hold open.
		if err := wsjson.Write(r.Context(), c, events.Event{Type: events.TypeChange, Entity: events.EntityMap, Action: "update"}); err != nil {
			return
		}

		<-r.Context().Done()
	}))

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(srv.URL, keyID, key)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	trigger := make(chan struct{}, 10)
	logs := newLogStore()

	go runListener(ctx, client, uuid.New(), "test-remote", trigger, logs)

	select {
	case <-trigger:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for a trigger after reconnect")
	}

	mu.Lock()
	got := conns
	mu.Unlock()

	if got < 2 {
		t.Fatalf("connection count = %d, want at least 2 (the listener should have reconnected)", got)
	}
}
