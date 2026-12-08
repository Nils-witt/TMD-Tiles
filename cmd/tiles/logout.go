package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"nilswitt.dev/tmd-kit/logout"
	"nilswitt.dev/tmd-kit/logoutbus"

	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/store"
)

// LogoutConfig shares OpenID Connect back-channel logouts with the other
// services over RabbitMQ. An empty AMQPURL keeps them to this server.
type LogoutConfig struct {
	AMQPURL  string
	Exchange string
	Queue    string
	// Retention is how long a logout is remembered.
	Retention time.Duration
}

func logoutFlags() func() (LogoutConfig, error) {
	url := flag.String("amqp-url", envOrDefault("AMQP_URL", ""), "RabbitMQ URL, amqp://user:pass@host:5672/vhost or amqps://..., sharing OpenID Connect back-channel logouts with the other services (the API, address-serv): the logouts this server receives are published, and theirs applied here; empty keeps them to this server (env AMQP_URL)")
	exchange := flag.String("amqp-logout-exchange", envOrDefault("AMQP_LOGOUT_EXCHANGE", "oidc.logout"), "fanout exchange every service publishes its back-channel logouts to, the same in all of them (env AMQP_LOGOUT_EXCHANGE)")
	queue := flag.String("amqp-logout-queue", envOrDefault("AMQP_LOGOUT_QUEUE", "oidc.logout.tiles"), "this server's durable queue on -amqp-logout-exchange, shared by its replicas (env AMQP_LOGOUT_QUEUE)")
	retention := flag.String("oidc-logout-retention", envOrDefault("OIDC_LOGOUT_RETENTION", "24h"), "how long a back-channel logout is remembered, as a Go duration; longer than the provider's access tokens live (env OIDC_LOGOUT_RETENTION)")

	return func() (LogoutConfig, error) {
		d, err := time.ParseDuration(*retention)
		if err != nil || d <= 0 {
			return LogoutConfig{}, fmt.Errorf("oidc-logout-retention %q must be a positive Go duration", *retention)
		}

		c := LogoutConfig{
			AMQPURL:   strings.TrimSpace(*url),
			Exchange:  strings.TrimSpace(*exchange),
			Queue:     strings.TrimSpace(*queue),
			Retention: d,
		}

		return c, c.Validate()
	}
}

// Validate requires an amqp(s) URL and names for the exchange and queue.
func (c LogoutConfig) Validate() error {
	if c.AMQPURL == "" {
		return nil
	}

	if !strings.HasPrefix(c.AMQPURL, "amqp://") && !strings.HasPrefix(c.AMQPURL, "amqps://") {
		return errors.New("amqp-url must start with amqp:// or amqps://")
	}

	if c.Exchange == "" || c.Queue == "" {
		return errors.New("amqp-logout-exchange and amqp-logout-queue must not be empty")
	}

	return nil
}

// logoutOrigin names this server in the logouts it announces.
const logoutOrigin = "tiles"

// startLogouts loads the logouts still in effect and keeps them in sync until
// ctx is done; with an AMQP URL it also shares them with the other services.
// verifier checks the back-channel logout tokens sent to this server.
func startLogouts(ctx context.Context, config LogoutConfig, verifier logout.TokenVerifier, st *store.Store, hub *events.Hub, instanceName string) (*logout.Service, error) {
	deps := logout.Deps{
		Origin:    logoutOrigin,
		Verifier:  verifier,
		Store:     st.ProviderLogouts(),
		Sessions:  sessionEnder{st: st, hub: hub},
		Retention: config.Retention,
	}

	var bus *logoutbus.Bus

	if config.AMQPURL != "" {
		bus = logoutbus.New(logoutbus.Options{
			URL: config.AMQPURL, Exchange: config.Exchange, Queue: config.Queue, Name: "tmd-tiles " + instanceName,
		})
		deps.Broadcast = bus
	} else {
		slog.Warn("no -amqp-url is set, so back-channel logouts are not shared with the other services")
	}

	logouts := logout.New(deps)

	loadCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if err := logouts.Load(loadCtx); err != nil {
		return nil, err
	}

	go logouts.Run(ctx)

	if bus != nil {
		go bus.Run(ctx, logouts.Receive)
	}

	return logouts, nil
}

// sessionEnder ends what a logout signs out of on this server: the login
// sessions it revokes, and the /ws connections of their users.
type sessionEnder struct {
	st  *store.Store
	hub *events.Hub
}

// EndForLogout implements logout.SessionEnder.
func (e sessionEnder) EndForLogout(ctx context.Context, l logout.Logout, now time.Time) (int, error) {
	usernames, err := e.st.RevokeOIDCLoginSessions(ctx, l.Subject, l.SID, l.RevokesSessionsBefore(now))
	if err != nil {
		return 0, fmt.Errorf("revoke login sessions of logout: %w", err)
	}

	closed := 0
	for _, username := range usernames {
		closed += e.hub.DisconnectUser(username)
	}

	if closed > 0 {
		slog.InfoContext(ctx, "closed connections of signed-out users", "logout_id", l.ID, "connections_closed", closed)
	}

	return len(usernames), nil
}
