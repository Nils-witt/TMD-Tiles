package auth

import (
	"net"
	"net/http"
	"sync"
	"time"

	"nilswitt.dev/tileserve-go/internal/httputil"
)

const (
	// loginBurst is how many failed logins a client may make back to back
	// before being throttled.
	loginBurst = 10

	// 5 attempts a minute, 300 an hour per client, sustained.
	loginRefill = 12 * time.Second

	// Fully refilled buckets are indistinguishable from none, so sweeping them
	// keeps only recently failing clients in the map.
	loginSweepInterval = time.Minute

	// ipv6PrefixBits groups IPv6 clients by /64, so rotating through one's own
	// addresses doesn't reset the limit.
	ipv6PrefixBits = 64
)

// LoginLimiter throttles failed password logins per client IP with a token
// bucket. Every attempt spends a token up front, so concurrent requests can't
// overrun the limit, and a successful login refunds it, so many users behind
// one NAT logging in correctly are never throttled. Clients are keyed by IP,
// never username, so an attacker can't lock a user out by failing logins in
// their name. It is safe for concurrent use.
type LoginLimiter struct {
	trustedProxies []*net.IPNet
	now            func() time.Time

	mu        sync.Mutex
	buckets   map[string]*loginBucket
	lastSweep time.Time
}

type loginBucket struct {
	tokens  float64
	updated time.Time
}

// NewLoginLimiter believes forwarding headers only from trustedProxies.
func NewLoginLimiter(trustedProxies []*net.IPNet) *LoginLimiter {
	return &LoginLimiter{
		trustedProxies: trustedProxies,
		now:            time.Now,
		buckets:        map[string]*loginBucket{},
	}
}

func (l *LoginLimiter) clientKey(r *http.Request) string {
	ip := httputil.ClientIP(r, l.trustedProxies)
	if ip == nil {
		return "unknown"
	}

	if ip.To4() == nil {
		ip = ip.Mask(net.CIDRMask(ipv6PrefixBits, 8*net.IPv6len))
	}

	return ip.String()
}

// take spends nothing when no attempt is left and returns how long until the
// next one is available.
func (l *LoginLimiter) take(key string) (ok bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweep(now)

	b, found := l.buckets[key]
	if !found {
		b = &loginBucket{tokens: loginBurst, updated: now}
		l.buckets[key] = b
	}

	b.refill(now)

	if b.tokens < 1 {
		return false, time.Duration((1 - b.tokens) * float64(loginRefill))
	}

	b.tokens--

	return true, 0
}

func (l *LoginLimiter) refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	b, found := l.buckets[key]
	if !found {
		return
	}

	b.refill(l.now())
	b.tokens = min(loginBurst, b.tokens+1)
}

// sweep must be called with l.mu held.
func (l *LoginLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < loginSweepInterval {
		return
	}

	l.lastSweep = now

	for key, b := range l.buckets {
		if b.refill(now); b.tokens >= loginBurst {
			delete(l.buckets, key)
		}
	}
}

func (b *loginBucket) refill(now time.Time) {
	if elapsed := now.Sub(b.updated); elapsed > 0 {
		b.tokens = min(loginBurst, b.tokens+float64(elapsed)/float64(loginRefill))
		b.updated = now
	}
}
