// Package postgres implements the PostgreSQL persistence.
package postgres

import (
	"sync"
	"time"
)

// ttlCache keeps frequently read, rarely changed rows off the database on the
// tile-serving hot path, picking up changes within one ttl.
//
// Expired entries are dropped when get finds them and by a sweep in set at most
// once per ttl, so keys never read again don't pile up for the life of the
// process.
type ttlCache[K comparable, V any] struct {
	ttl time.Duration

	mu        sync.RWMutex
	m         map[K]ttlEntry[V]
	nextSweep time.Time
}

type ttlEntry[V any] struct {
	value   V
	expires time.Time
}

func newTTLCache[K comparable, V any](ttl time.Duration) *ttlCache[K, V] {
	return &ttlCache[K, V]{ttl: ttl, m: make(map[K]ttlEntry[V])}
}

func (c *ttlCache[K, V]) get(key K) (V, bool) {
	c.mu.RLock()
	e, ok := c.m[key]
	c.mu.RUnlock()

	var zero V

	if !ok {
		return zero, false
	}

	if now := time.Now(); now.After(e.expires) {
		c.mu.Lock()
		// A set may have refreshed the entry since the read lock was released.
		if e, ok := c.m[key]; ok && now.After(e.expires) {
			delete(c.m, key)
		}
		c.mu.Unlock()

		return zero, false
	}

	return e.value, true
}

func (c *ttlCache[K, V]) set(key K, value V) {
	now := time.Now()

	c.mu.Lock()
	defer c.mu.Unlock()

	c.m[key] = ttlEntry[V]{value: value, expires: now.Add(c.ttl)}

	if now.After(c.nextSweep) {
		c.sweepLocked(now)
		c.nextSweep = now.Add(c.ttl)
	}
}

// sweepLocked must be called with c.mu held for writing.
func (c *ttlCache[K, V]) sweepLocked(now time.Time) {
	for k, e := range c.m {
		if now.After(e.expires) {
			delete(c.m, k)
		}
	}
}

func (c *ttlCache[K, V]) invalidate(key K) {
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

// invalidateWhere is for changes affecting keys that can't be listed up front,
// e.g. every per-map entry of one user.
func (c *ttlCache[K, V]) invalidateWhere(match func(K) bool) {
	c.mu.Lock()
	for k := range c.m {
		if match(k) {
			delete(c.m, k)
		}
	}
	c.mu.Unlock()
}

// clear is for changes affecting keys the cache can't look up in reverse, e.g.
// a group's permissions affect all its members.
func (c *ttlCache[K, V]) clear() {
	c.mu.Lock()
	c.m = make(map[K]ttlEntry[V])
	c.mu.Unlock()
}
