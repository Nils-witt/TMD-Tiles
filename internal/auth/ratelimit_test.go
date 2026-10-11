package auth

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// fakeClock is a manually advanced time source for LoginLimiter.now.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func newTestLoginLimiter() (*LoginLimiter, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	l := NewLoginLimiter(nil)
	l.now = clock.now

	return l, clock
}

// takeN calls take n times for key, failing the test if any is refused.
func takeN(t *testing.T, l *LoginLimiter, key string, n int) {
	t.Helper()

	for i := range n {
		if ok, _ := l.take(key); !ok {
			t.Fatalf("take #%d refused, want allowed", i+1)
		}
	}
}

func TestLoginLimiterTake(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// run spends attempts for "a" and returns the outcome of one more.
		run            func(t *testing.T, l *LoginLimiter, clock *fakeClock) (bool, time.Duration)
		wantOK         bool
		wantRetryAfter time.Duration
	}{
		{
			name: "burst is allowed",
			run: func(t *testing.T, l *LoginLimiter, _ *fakeClock) (bool, time.Duration) {
				t.Helper()
				takeN(t, l, "a", loginBurst-1)

				return l.take("a")
			},
			wantOK: true,
		},
		{
			name: "attempt past the burst is refused with retry-after",
			run: func(t *testing.T, l *LoginLimiter, _ *fakeClock) (bool, time.Duration) {
				t.Helper()
				takeN(t, l, "a", loginBurst)

				return l.take("a")
			},
			wantOK:         false,
			wantRetryAfter: loginRefill,
		},
		{
			name: "one attempt is earned back after the refill interval",
			run: func(t *testing.T, l *LoginLimiter, clock *fakeClock) (bool, time.Duration) {
				t.Helper()
				takeN(t, l, "a", loginBurst)
				clock.t = clock.t.Add(loginRefill)

				return l.take("a")
			},
			wantOK: true,
		},
		{
			name: "refunded attempts don't count",
			run: func(t *testing.T, l *LoginLimiter, _ *fakeClock) (bool, time.Duration) {
				t.Helper()

				for range 3 * loginBurst {
					takeN(t, l, "a", 1)
					l.refund("a")
				}

				takeN(t, l, "a", loginBurst-1)

				return l.take("a")
			},
			wantOK: true,
		},
		{
			name: "other clients are unaffected",
			run: func(t *testing.T, l *LoginLimiter, _ *fakeClock) (bool, time.Duration) {
				t.Helper()
				takeN(t, l, "b", loginBurst)

				return l.take("a")
			},
			wantOK: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, clock := newTestLoginLimiter()

			ok, retryAfter := tt.run(t, l, clock)
			if ok != tt.wantOK || retryAfter != tt.wantRetryAfter {
				t.Fatalf("take() = (%v, %v), want (%v, %v)", ok, retryAfter, tt.wantOK, tt.wantRetryAfter)
			}
		})
	}
}

func TestLoginLimiterSweep(t *testing.T) {
	t.Parallel()

	l, clock := newTestLoginLimiter()

	takeN(t, l, "refilled", 1)
	clock.t = clock.t.Add(loginSweepInterval)
	takeN(t, l, "recent", 1)

	if _, found := l.buckets["refilled"]; found {
		t.Error("bucket refilled to the burst was not swept")
	}

	if _, found := l.buckets["recent"]; !found {
		t.Error("bucket with a recent failure was swept")
	}
}

func TestLoginLimiterClientKey(t *testing.T) {
	t.Parallel()

	_, proxies, err := net.ParseCIDR("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		remoteAddr string
		forwarded  string
		want       string
	}{
		{name: "ipv4 remote addr", remoteAddr: "192.0.2.1:1234", want: "192.0.2.1"},
		{name: "ipv6 grouped by /64", remoteAddr: "[2001:db8:1:2:3:4:5:6]:1234", want: "2001:db8:1:2::"},
		{name: "forwarded client behind trusted proxy", remoteAddr: "10.0.0.1:1234", forwarded: "198.51.100.7", want: "198.51.100.7"},
		{name: "forwarded header from untrusted peer ignored", remoteAddr: "192.0.2.1:1234", forwarded: "198.51.100.7", want: "192.0.2.1"},
		{name: "unparseable address", remoteAddr: "garbage", want: "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := NewLoginLimiter([]*net.IPNet{proxies})

			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/login", nil)
			r.RemoteAddr = tt.remoteAddr

			if tt.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tt.forwarded)
			}

			if got := l.clientKey(r); got != tt.want {
				t.Fatalf("clientKey() = %q, want %q", got, tt.want)
			}
		})
	}
}
