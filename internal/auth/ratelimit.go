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

	// loginRefill is how long it takes a throttled client to earn back one
	// attempt: 5 a minute, 300 an hour per client, sustained.
	loginRefill = 12 * time.Second

	// loginSweepInterval is how often take drops buckets that have refilled
	// completely, which are indistinguishable from having none, so the map
	// only holds clients that failed recently.
	loginSweepInterval = time.Minute

	// ipv6PrefixBits groups IPv6 clients by /64, the smallest block a site is
	// usually given, so rotating through one's own addresses doesn't reset
	// the limit.
	ipv6PrefixBits = 64
)

// LoginLimiter throttles failed password logins per client IP, as a brake on
// online password guessing against local accounts. Each client gets a token
// bucket of loginBurst attempts that refills one per loginRefill. Every
// attempt spends a token up front, so concurrent requests
// can't overrun the limit, and a successful login gives its token back, so
// only failures count: many users behind one NAT logging in correctly are
// never throttled.
//
// Clients are keyed by the trusted client IP (see httputil.ClientIP), never
// by username, so an attacker can't lock a legitimate user out by failing
// logins in their name. It is safe for concurrent use.
type LoginLimiter struct {
	trustedProxies []*net.IPNet
	now            func() time.Time

	mu        sync.Mutex
	buckets   map[string]*loginBucket
	lastSweep time.Time
}

// loginBucket is one client's remaining attempts as of updated.
type loginBucket struct {
	tokens  float64
	updated time.Time
}

// NewLoginLimiter returns a LoginLimiter that resolves client IPs believing
// the forwarding headers of trustedProxies only.
func NewLoginLimiter(trustedProxies []*net.IPNet) *LoginLimiter {
	return &LoginLimiter{
		trustedProxies: trustedProxies,
		now:            time.Now,
		buckets:        map[string]*loginBucket{},
	}
}

// clientKey returns the bucket key for r's client.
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

// take spends one attempt for key. If none is left it spends nothing and
// returns false along with how long until the next attempt is available.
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

// refund gives back an attempt spent by take, for a login that succeeded.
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

// sweep drops full buckets at most once per loginSweepInterval. The caller
// must hold l.mu.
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

// refill credits b with the attempts earned since it was last updated.
func (b *loginBucket) refill(now time.Time) {
	if elapsed := now.Sub(b.updated); elapsed > 0 {
		b.tokens = min(loginBurst, b.tokens+float64(elapsed)/float64(loginRefill))
		b.updated = now
	}
}
