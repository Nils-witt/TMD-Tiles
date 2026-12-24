package main

import (
	"context"
	"log/slog"

	"nilswitt.dev/tmd-kit/tokens"
	"nilswitt.dev/tmd-kit/userbus"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

// userEventsQueue is the tile server's queue on the tmd.users exchange,
// shared by its instances, so the broker keeps the events of a disabled
// user while every instance is down.
const userEventsQueue = "tmd.users.tiles"

// startUserEvents revokes the static tokens of the users the API's directory
// sync disables, and shuts out their client certificates, until ctx is done.
// Without an AMQP URL it does nothing: such a user's tokens and certificates
// keep working until their account is deleted here.
func startUserEvents(ctx context.Context, amqpURL string, st *postgres.Store, instanceName string) {
	if amqpURL == "" {
		slog.Warn("no AMQP_URL is set, so the tokens and client certificates of users disabled in the directory keep working")
		return
	}

	bus := userbus.New(userbus.Options{
		URL: amqpURL, Queue: userEventsQueue, Origin: logoutOrigin, Name: "tmd-tiles users " + instanceName,
	})

	go bus.Run(ctx, userbus.DisableUsers(st, userbus.RevokeTokens(tokens.NewStore(st.Pool()), slog.Default())))
}
