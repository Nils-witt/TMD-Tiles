package amqpconn

import (
	"context"
	"errors"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

func TestBackoff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		due, uptime        time.Duration
		wantWait, wantNext time.Duration
	}{
		{"first failure", minReconnectDelay, 0, time.Second, 2 * time.Second},
		{"doubles", 4 * time.Second, time.Second, 4 * time.Second, 8 * time.Second},
		{"caps the next delay", 20 * time.Second, time.Second, 20 * time.Second, maxReconnectDelay},
		{"stays at the cap", maxReconnectDelay, time.Second, maxReconnectDelay, maxReconnectDelay},
		{"up exactly the cap keeps the delay", 16 * time.Second, maxReconnectDelay, 16 * time.Second, maxReconnectDelay},
		{"up a while resets", maxReconnectDelay, maxReconnectDelay + time.Second, time.Second, 2 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			wait, next := backoff(tt.due, tt.uptime)
			if wait != tt.wantWait || next != tt.wantNext {
				t.Errorf("backoff(%v, %v) = %v, %v; want %v, %v", tt.due, tt.uptime, wait, next, tt.wantWait, tt.wantNext)
			}
		})
	}
}

func TestPublishWithoutConnection(t *testing.T) {
	t.Parallel()

	c := New(Options{})

	called := false

	err := c.Publish(func(*amqp.Channel) error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrNotConnected) || called {
		t.Errorf("Publish = %v, called %v; want ErrNotConnected without calling fn", err, called)
	}

	if c.Connected() {
		t.Error("connected without Run")
	}
}

// TestRunReportsFailedDialsUntilCancelled dials a closed port: setup is never
// reached, every failure is reported with the backoff delay, and Run returns
// once ctx is done.
func TestRunReportsFailedDialsUntilCancelled(t *testing.T) {
	t.Parallel()

	c := New(Options{URL: "amqp://127.0.0.1:1/", Name: "test"})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	lost := make(chan time.Duration, 1)
	done := make(chan struct{})

	go func() {
		defer close(done)

		c.Run(ctx, func(context.Context, *amqp.Connection) (*amqp.Channel, ServeFunc, error) {
			t.Error("setup called without a connection")
			return nil, nil, errors.New("unreachable")
		}, func(_ context.Context, err error, retryIn time.Duration) {
			if err == nil {
				t.Error("lost without an error")
			}

			select {
			case lost <- retryIn:
			default:
			}
		})
	}()

	select {
	case retryIn := <-lost:
		if retryIn != minReconnectDelay {
			t.Errorf("retry in %v, want %v", retryIn, minReconnectDelay)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no lost connection reported")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}

	if c.Connected() {
		t.Error("connected after a failed dial")
	}
}
