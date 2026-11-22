package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/addresssync"
	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/servicebus"
	"nilswitt.dev/tileserve-go/internal/version"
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

// DiscoveryConfig lets this server announce itself over the message broker
// (AMQP_URL) and find the address server there, with a token it hands out.
// An empty Secret turns it off.
type DiscoveryConfig struct {
	// Secret is shared by every service; messages not signed with it are
	// ignored.
	Secret string
	// URL is where the other services reach this server.
	URL              string
	AnnounceInterval time.Duration
}

// discoveryFlags defines the service discovery flags; the returned function
// reads them once flag.Parse has run.
func discoveryFlags() func() (DiscoveryConfig, error) {
	secret := flag.String("service-discovery-secret", envOrDefault("SERVICE_DISCOVERY_SECRET", ""), "secret shared by the TMD services, at least 32 bytes; with -amqp-url this server announces itself and, without -address-server-url, finds the address server and gets its API token over the broker; empty turns it off (env SERVICE_DISCOVERY_SECRET)")
	url := flag.String("service-url", envOrDefault("SERVICE_URL", ""), "base URL the other services reach this server at, e.g. http://tiles:80; announced with service discovery, required with -service-discovery-secret (env SERVICE_URL)")
	interval := flag.String("service-announce-interval", envOrDefault("SERVICE_ANNOUNCE_INTERVAL", servicebus.DefaultAnnounceInterval.String()), "how often this server announces itself, as a Go duration (env SERVICE_ANNOUNCE_INTERVAL)")

	return func() (DiscoveryConfig, error) {
		announceInterval, err := time.ParseDuration(*interval)
		if err != nil || announceInterval < time.Second {
			return DiscoveryConfig{}, fmt.Errorf("service-announce-interval %q must be a Go duration of at least 1s", *interval)
		}

		return DiscoveryConfig{
			Secret:           strings.TrimSpace(*secret),
			URL:              strings.TrimSpace(*url),
			AnnounceInterval: announceInterval,
		}, nil
	}
}

// Validate checks the secret and the announced URL when discovery is on.
func (c DiscoveryConfig) Validate() error {
	if c.Secret == "" {
		return nil
	}

	if len(c.Secret) < servicebus.MinSecretLen {
		return fmt.Errorf("service-discovery-secret must be at least %d bytes", servicebus.MinSecretLen)
	}

	if c.URL == "" {
		return errors.New("service-url is required with service-discovery-secret")
	}

	if err := httputil.ValidateBaseURL(c.URL, true); err != nil {
		return fmt.Errorf("service-url: %w", err)
	}

	return nil
}

// startDiscovery announces this server on the broker until ctx is done.
// With watchAddress, it also points address at the address server it finds
// there, with a token the address server issues for this instance.
func startDiscovery(ctx context.Context, config *ApplicationConfig, serverUUID uuid.UUID, address *addresssync.Client) error {
	cfg := config.Discovery
	if cfg.Secret == "" || config.Logout.AMQPURL == "" {
		return nil
	}

	bus, err := servicebus.New(servicebus.Options{
		URL:    config.Logout.AMQPURL,
		Secret: []byte(cfg.Secret),
		Name:   "tileserve-go discovery " + config.InstanceName,
		Self: servicebus.Announcement{
			Service: discoveryServiceName, InstanceID: serverUUID.String(), Name: config.InstanceName,
			URL: cfg.URL, Version: version.Version,
		},
		AnnounceInterval: cfg.AnnounceInterval,
	})
	if err != nil {
		return fmt.Errorf("service discovery: %w", err)
	}

	if config.AddressServer.Discover && address != nil {
		w := newAddressWatcher(bus, address, config.AddressServer.AllowHTTP)
		bus.Watch(addressServiceName, w.observe)
		address.OnUnauthorized(w.rejected)

		go w.run(ctx)
	}

	go bus.Run(ctx)

	slog.Info("service discovery on", "service_url", cfg.URL, "find_address_server", config.AddressServer.Discover)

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

	if err := httputil.ValidateBaseURL(a.URL, w.allowHTTP); err != nil {
		slog.Warn("ignored an address server announcement", "url", a.URL, "error", err, "hint", "set -address-server-allow-http for an http:// URL")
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
