package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"nilswitt.dev/tileserve-go/internal/servicebus"
)

type fakeTokens struct {
	mu     sync.Mutex
	calls  int
	tokens []string
	err    error
	ttl    time.Duration
}

func (f *fakeTokens) RequestToken(_ context.Context, service string) (string, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if service != addressServiceName {
		return "", time.Time{}, errors.New("wrong service " + service)
	}

	f.calls++

	if f.err != nil {
		return "", time.Time{}, f.err
	}

	token := f.tokens[min(f.calls, len(f.tokens))-1]

	var expires time.Time
	if f.ttl > 0 {
		expires = time.Now().Add(f.ttl)
	}

	return token, expires, nil
}

func (f *fakeTokens) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls
}

type fakeEndpoint struct {
	mu           sync.Mutex
	url, token   string
	setEndpoints int
}

func (f *fakeEndpoint) SetEndpoint(url, token string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.url, f.token = url, token
	f.setEndpoints++
}

func (f *fakeEndpoint) Endpoint() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.url
}

func (f *fakeEndpoint) get() (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.url, f.token
}

func addressAnnouncement(url string) servicebus.Announcement {
	return servicebus.Announcement{Service: addressServiceName, InstanceID: "a1", URL: url, IssuesTokens: true}
}

func TestAddressWatcherIgnoresBadAnnouncements(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a    servicebus.Announcement
	}{
		{"plain http without allow-http", addressAnnouncement("http://address:8080")},
		{"no tokens issued", servicebus.Announcement{Service: addressServiceName, URL: "https://address.example.com"}},
		{"not a URL", addressAnnouncement("not a url")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := newAddressWatcher(&fakeTokens{}, &fakeEndpoint{}, false)
			w.observe(tt.a)

			if url, due := w.due(); due || url != "" {
				t.Errorf("due() = %q, %v after %+v", url, due, tt.a)
			}
		})
	}
}

func TestAddressWatcherDue(t *testing.T) {
	t.Parallel()

	client := &fakeEndpoint{}
	w := newAddressWatcher(&fakeTokens{}, client, true)

	if _, due := w.due(); due {
		t.Fatal("due before any announcement")
	}

	w.observe(addressAnnouncement("http://address:8080/"))

	if url, due := w.due(); !due || url != "http://address:8080" {
		t.Fatalf("due() = %q, %v; want the announced URL", url, due)
	}

	// Found, with a token: nothing to do.
	w.token = "asv_a"

	client.SetEndpoint("http://address:8080", "asv_a")

	if _, due := w.due(); due {
		t.Error("due with a current token")
	}

	// A 401 for a token already replaced changes nothing.
	w.rejected("asv_old")

	if _, due := w.due(); due {
		t.Error("due after a 401 for a replaced token")
	}

	w.rejected("asv_a")

	if _, due := w.due(); !due {
		t.Error("not due after a 401 for the current token")
	}

	w.renew = false
	w.observe(addressAnnouncement("http://address-2:8080"))

	if url, due := w.due(); !due || url != "http://address-2:8080" {
		t.Errorf("due() = %q, %v after the address server moved", url, due)
	}
}

func TestAddressWatcherRun(t *testing.T) {
	t.Parallel()

	tokens := &fakeTokens{tokens: []string{"asv_1", "asv_2"}, ttl: time.Hour}
	client := &fakeEndpoint{}
	w := newAddressWatcher(tokens, client, true)

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	go w.run(ctx)

	w.observe(addressAnnouncement("http://address:8080"))
	waitFor(t, func() bool { _, token := client.get(); return token == "asv_1" })

	// Further announcements of the same server don't fetch a new token.
	w.observe(addressAnnouncement("http://address:8080"))
	time.Sleep(50 * time.Millisecond)

	if n := tokens.callCount(); n != 1 {
		t.Fatalf("RequestToken called %d times, want 1", n)
	}

	// A 401 renews it (after minTokenRequestGap).
	w.rejected("asv_1")
	waitFor(t, func() bool { _, token := client.get(); return token == "asv_2" })

	if url, _ := client.get(); url != "http://address:8080" {
		t.Errorf("url = %q", url)
	}
}

func TestAddressWatcherRunKeepsTryingAfterFailure(t *testing.T) {
	t.Parallel()

	tokens := &fakeTokens{err: servicebus.ErrNoReply}
	client := &fakeEndpoint{}
	w := newAddressWatcher(tokens, client, true)

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	go w.run(ctx)

	w.observe(addressAnnouncement("http://address:8080"))
	waitFor(t, func() bool { return tokens.callCount() == 1 })

	if url, token := client.get(); url != "" || token != "" {
		t.Errorf("endpoint set to %q, %q after a failed request", url, token)
	}

	if _, due := w.due(); !due {
		t.Error("not due any more after a failed request")
	}
}

func TestDiscoveryConfigValidate(t *testing.T) {
	t.Parallel()

	secret := "0123456789abcdef0123456789abcdef"

	tests := []struct {
		name string
		cfg  DiscoveryConfig
		ok   bool
	}{
		{"off", DiscoveryConfig{}, true},
		{"on", DiscoveryConfig{Secret: secret, URL: "http://tiles:80"}, true},
		{"short secret", DiscoveryConfig{Secret: "short", URL: "http://tiles:80"}, false},
		{"no URL", DiscoveryConfig{Secret: secret}, false},
		{"bad URL", DiscoveryConfig{Secret: secret, URL: "tiles"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.cfg.Validate(); (err == nil) != tt.ok {
				t.Errorf("Validate() = %v, want ok=%v", err, tt.ok)
			}
		})
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}

		time.Sleep(10 * time.Millisecond)
	}
}
