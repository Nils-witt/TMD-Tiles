package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"nilswitt.dev/tmd-kit/logout"
	"nilswitt.dev/tmd-kit/logoutbus"

	"nilswitt.dev/tmd-tiles/internal/config"
	"nilswitt.dev/tmd-tiles/internal/events"
	"nilswitt.dev/tmd-tiles/internal/store"
)

// logoutOrigin names this server in the logouts it announces.
const logoutOrigin = "tiles"

// startLogouts loads the logouts still in effect and keeps them in sync until
// ctx is done; with an AMQP URL it also shares them with the other services.
// verifier checks the back-channel logout tokens sent to this server.
func startLogouts(ctx context.Context, cfg config.Logout, verifier logout.TokenVerifier, st *store.Store, hub *events.Hub, instanceName string) (*logout.Service, error) {
	deps := logout.Deps{
		Origin:    logoutOrigin,
		Verifier:  verifier,
		Store:     st.ProviderLogouts(),
		Sessions:  sessionEnder{st: st, hub: hub},
		Retention: cfg.Retention,
	}

	var bus *logoutbus.Bus

	if cfg.AMQPURL != "" {
		bus = logoutbus.New(logoutbus.Options{
			URL: cfg.AMQPURL, Exchange: cfg.Exchange, Queue: cfg.Queue, Name: "tmd-tiles " + instanceName,
		})
		deps.Broadcast = bus
	} else {
		slog.Warn("no AMQP_URL is set, so back-channel logouts are not shared with the other services")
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
