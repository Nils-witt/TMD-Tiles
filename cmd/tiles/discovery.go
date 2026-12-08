package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tmd-kit/buildinfo"
	"nilswitt.dev/tmd-kit/servicebus"
	"nilswitt.dev/tmd-tiles/internal/config"
	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/addresssync"
)

const (
	// discoveryServiceName is what this server announces itself as.
	discoveryServiceName = "tiles"
	// addressServiceName is the service address-serv announces.
	addressServiceName = "address"
	// minTokenRequestGap spaces out token requests, so a burst of 401s or
	// announcements doesn't flood the address server.
	minTokenRequestGap = 5 * time.Second
)

// startDiscovery announces this server on the broker until ctx is done.
// With watchAddress, it also points address at the address server it finds
// there, with a token the address server issues for this instance.
func startDiscovery(ctx context.Context, cfg *config.Config, serverUUID uuid.UUID, address *addresssync.Client) error {
	d := cfg.Discovery
	if d.Secret == "" || cfg.Logout.AMQPURL == "" {
		return nil
	}

	bus, err := servicebus.New(servicebus.Options{
		URL:    cfg.Logout.AMQPURL,
		Secret: []byte(d.Secret),
		Name:   "tmd-tiles discovery " + cfg.InstanceName,
		Self: servicebus.Announcement{
			Service: discoveryServiceName, InstanceID: serverUUID.String(), Name: cfg.InstanceName,
			URL: d.URL, Version: buildinfo.Get().Version,
		},
		AnnounceInterval: d.AnnounceInterval,
	})
	if err != nil {
		return fmt.Errorf("service discovery: %w", err)
	}

	if cfg.AddressServer.Discover && address != nil {
		w := newAddressWatcher(bus, address, cfg.AddressServer.AllowHTTP)
		bus.Watch(addressServiceName, w.observe)
		address.OnUnauthorized(w.rejected)

		go w.run(ctx)
	}

	go bus.Run(ctx)

	slog.Info("service discovery on", "service_url", d.URL, "find_address_server", cfg.AddressServer.Discover)

	return nil
}

// tokenRequester gets a token from another service; *servicebus.Bus
// implements it.
type tokenRequester interface {
	RequestToken(ctx context.Context, service string) (string, time.Time, error)
}

// addressEndpoint is where the found address server goes;
// *addresssync.Client implements it.
type addressEndpoint interface {
	SetEndpoint(baseURL, token string)
	Endpoint() string
}

// addressWatcher keeps an addressEndpoint pointed at the announced address
// server with a valid token: it asks for a token when the address server is
// first seen or moves, at half the token's lifetime, and after a 401.
type addressWatcher struct {
	tokens    tokenRequester
	client    addressEndpoint
	allowHTTP bool
	now       func() time.Time

	// wake is poked (never blocking) when there may be work for run.
	wake chan struct{}

	mu        sync.Mutex
	announced string
	token     string
	// renewAt is when the token is due for renewal; zero for never.
	renewAt time.Time
	// renew asks for a new token at the next chance.
	renew bool
}

func newAddressWatcher(tokens tokenRequester, client addressEndpoint, allowHTTP bool) *addressWatcher {
	return &addressWatcher{tokens: tokens, client: client, allowHTTP: allowHTTP, now: time.Now, wake: make(chan struct{}, 1)}
}

// observe takes an address server announcement. It runs on the bus's
// goroutine, so it only records it.
func (w *addressWatcher) observe(a servicebus.Announcement) {
	if !a.IssuesTokens {
		return
	}

	if err := domain.ValidateBaseURL(a.URL, w.allowHTTP); err != nil {
		slog.Warn("ignored an address server announcement", "url", a.URL, "error", err, "hint", "set ADDRESS_SERVER_ALLOW_HTTP for an http:// URL")
		return
	}

	w.mu.Lock()
	w.announced = strings.TrimSuffix(a.URL, "/")
	w.mu.Unlock()

	w.poke()
}

// rejected is told of a 401 for token. A 401 for a token already replaced
// is ignored, so requests in flight during a renewal don't start another.
func (w *addressWatcher) rejected(token string) {
	w.mu.Lock()

	stale := token == w.token
	if stale {
		w.renew = true
	}
	w.mu.Unlock()

	if stale {
		w.poke()
	}
}

func (w *addressWatcher) poke() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// run asks for tokens when needed until ctx is done.
func (w *addressWatcher) run(ctx context.Context) {
	renewTimer := time.NewTimer(time.Hour)
	defer renewTimer.Stop()

	var lastRequest time.Time

	for {
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-renewTimer.C:
		}

		url, due := w.due()
		if !due {
			resetTimer(renewTimer, w.untilRenewal())
			continue
		}

		if wait := minTokenRequestGap - w.now().Sub(lastRequest); wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}

		lastRequest = w.now()
		w.refresh(ctx, url)
		resetTimer(renewTimer, w.untilRenewal())
	}
}

// due returns the announced URL and whether a token must be fetched for it.
func (w *addressWatcher) due() (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.announced == "" {
		return "", false
	}

	renewalDue := !w.renewAt.IsZero() && !w.now().Before(w.renewAt)

	return w.announced, w.renew || renewalDue || w.token == "" || w.announced != w.client.Endpoint()
}

func (w *addressWatcher) untilRenewal() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.renewAt.IsZero() {
		return time.Hour
	}

	return max(w.renewAt.Sub(w.now()), time.Second)
}

// refresh fetches a token and points the client at url with it. A failure
// is logged; the next announcement tries again.
func (w *addressWatcher) refresh(ctx context.Context, url string) {
	token, expiresAt, err := w.tokens.RequestToken(ctx, addressServiceName)
	if err != nil {
		slog.Warn("failed to get an address server token", "url", url, "error", err)
		return
	}

	now := w.now()

	w.mu.Lock()
	w.token = token
	w.renew = false
	w.renewAt = time.Time{}

	if !expiresAt.IsZero() {
		w.renewAt = now.Add(expiresAt.Sub(now) / 2)
	}
	w.mu.Unlock()

	w.client.SetEndpoint(url, token)

	slog.Info("address server found", "url", url, "token_expires_at", expiresAt)
}

func resetTimer(t *time.Timer, d time.Duration) {
	t.Stop()

	select {
	case <-t.C:
	default:
	}

	t.Reset(d)
}
