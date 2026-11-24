// Package amqpconn keeps a RabbitMQ connection up for a message bus: it
// dials the broker, lets the bus declare its topology and serve the
// session, and reconnects with backoff when the connection is lost. While a
// session is up it guards the channel the bus publishes on.
//
// It was split out of servicebus and logoutbus, which each carried their
// own copy of this connection lifecycle; each keeps only its own topology,
// messages and delivery handling.
package amqpconn

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	minReconnectDelay = time.Second
	maxReconnectDelay = 30 * time.Second
)

// ErrNotConnected is returned while the client has no broker connection.
var ErrNotConnected = errors.New("not connected to the message broker")

// Options configures a Client.
type Options struct {
	// URL is amqp://user:pass@host:5672/vhost or amqps://… for TLS.
	URL string
	// Name names the connection in the broker's management UI.
	Name string
}

// SetupFunc declares one connection's topology on conn and starts
// consuming. It returns the channel Publish hands out for this session and
// serve, which handles the session until it fails or ctx is done.
type SetupFunc func(ctx context.Context, conn *amqp.Connection) (pub *amqp.Channel, serve ServeFunc, err error)

// ServeFunc handles one connected session. closed receives the error the
// connection closed with; serve returns an error then, and nil once ctx is
// done.
type ServeFunc func(ctx context.Context, closed <-chan *amqp.Error) error

// LostFunc is told that a session ended with err and the next connection
// attempt follows in retryIn. It typically logs.
type LostFunc func(ctx context.Context, err error, retryIn time.Duration)

// Client runs the sessions of one bus, one connection at a time.
type Client struct {
	opts Options

	mu sync.Mutex
	// pub is the session's publisher channel, nil while disconnected.
	pub *amqp.Channel
}

// New creates a Client; Run connects it.
func New(opts Options) *Client {
	return &Client{opts: opts}
}

// Connected reports whether a session is set up.
func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.pub != nil
}

// Publish calls fn with the session's publisher channel, holding it for
// fn's duration so publishes don't interleave. Without a session it fails
// with ErrNotConnected and doesn't call fn.
func (c *Client) Publish(fn func(pub *amqp.Channel) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.pub == nil {
		return ErrNotConnected
	}

	return fn(c.pub)
}

// Run runs sessions set up by setup until ctx is done, telling lost about
// every session that ended and waiting with backoff before the next one. It
// is meant to run in its own goroutine.
func (c *Client) Run(ctx context.Context, setup SetupFunc, lost LostFunc) {
	delay := minReconnectDelay

	for ctx.Err() == nil {
		start := time.Now()

		err := c.session(ctx, setup)
		if ctx.Err() != nil {
			return
		}

		var wait time.Duration

		wait, delay = backoff(delay, time.Since(start))

		lost(ctx, err, wait)

		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// backoff returns how long to wait before reconnecting, given the delay due
// and how long the session that ended was up, and the delay due after that.
// A session that was up a while resets the delay, so it is retried soon.
func backoff(due, uptime time.Duration) (wait, next time.Duration) {
	if uptime > maxReconnectDelay {
		due = minReconnectDelay
	}

	return due, min(due*2, maxReconnectDelay)
}

// session runs one connection until it fails or ctx is done.
func (c *Client) session(ctx context.Context, setup SetupFunc) error {
	cfg := amqp.Config{Properties: amqp.NewConnectionProperties()}
	cfg.Properties.SetClientConnectionName(c.opts.Name)

	conn, err := amqp.DialConfig(c.opts.URL, cfg)
	if err != nil {
		return fmt.Errorf("connecting: %w", err)
	}

	defer func() { _ = conn.Close() }()

	pub, serve, err := setup(ctx, conn)
	if err != nil {
		return err
	}

	c.setPublisher(pub)
	defer c.setPublisher(nil)

	return serve(ctx, conn.NotifyClose(make(chan *amqp.Error, 1)))
}

func (c *Client) setPublisher(pub *amqp.Channel) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.pub = pub
}
