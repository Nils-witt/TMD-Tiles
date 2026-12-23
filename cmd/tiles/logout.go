package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"nilswitt.dev/tmd-kit/logout"
	"nilswitt.dev/tmd-kit/logoutbus"

	"nilswitt.dev/tmd-tiles/internal/config"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

// logoutOrigin names this server in the logouts it announces.
const logoutOrigin = "tiles"

// startLogouts loads the logouts still in effect and keeps them in sync until
// ctx is done; with an AMQP URL it also shares them with the other services.
// verifier checks the back-channel logout tokens sent to this server.
func startLogouts(ctx context.Context, cfg *config.Config, verifier logout.TokenVerifier, st *postgres.Store, hub *events.Hub) (*logout.Service, error) {
	deps := logout.Deps{
		Origin:    logoutOrigin,
		Verifier:  verifier,
		Store:     st.ProviderLogouts(),
		Sessions:  sessionEnder{st: st, hub: hub},
		Retention: cfg.Logout.Retention,
	}

	var bus *logoutbus.Bus

	switch {
	case cfg.Instance.ReadOnly():
		// The cloud's logouts arrive with the replicated data.
	case cfg.Logout.AMQPURL != "":
		bus = logoutbus.New(logoutbus.Options{
			URL: cfg.Logout.AMQPURL, Exchange: cfg.Logout.Exchange, Queue: cfg.Logout.Queue, Name: "tmd-tiles " + cfg.InstanceName,
		})
		deps.Broadcast = bus
	default:
		slog.Warn("no AMQP_URL is set, so back-channel logouts are not shared with the other services")
	}

	logouts := logout.New(deps)

	loadCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if err := logouts.Load(loadCtx); err != nil {
		return nil, err
	}

	if cfg.Instance.ReadOnly() {
		// Run would delete the expired ones, which are the cloud's.
		return logouts, nil
	}

	go logouts.Run(ctx)

	if bus != nil {
		go bus.Run(ctx, logouts.Receive)
	}

	return logouts, nil
}

// sessionEnder ends what a logout signs out of on this server beyond the
// access tokens logout.Service refuses: the /ws connections of the user it
// names. A logout naming only a provider session (sid) can't be traced to a
// user here, so its connections stay open until they reconnect, when the
// refused token fails.
type sessionEnder struct {
	st  *postgres.Store
	hub *events.Hub
}

// EndForLogout implements logout.SessionEnder.
func (e sessionEnder) EndForLogout(ctx context.Context, l logout.Logout, _ time.Time) (int, error) {
	if l.Subject == "" {
		return 0, nil
	}

	username, err := e.st.FindUserByOIDCSubject(ctx, l.Subject)
	if errors.Is(err, domain.ErrUserNotFound) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("find the user of a logout: %w", err)
	}

	closed := e.hub.DisconnectUser(username)
	if closed > 0 {
		slog.InfoContext(ctx, "closed connections of a signed-out user", "logout_id", l.ID, "user", username, "connections_closed", closed)
	}

	return closed, nil
}
