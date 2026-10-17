// Package store implements PostgreSQL-backed persistence for tileserve-go:
// users, maps, map versions, permissions, geo objects, and login sessions
// with their refresh tokens.
package store

import (
	"sync"
	"time"
)

// ttlCache is a generic, short-lived read cache. It's used to keep
// frequently-read, rarely-changed rows (maps, permissions) out of the
// database on the tile-serving hot path, while still picking up changes
// within one ttl window.
//
// Expired entries are dropped, not just ignored: when get finds one, and in
// a sweep of the whole map at most once per ttl, run by set. Without that,
// keys that are never read again (a login session, a user/map pair) would
// pile up for the life of the process. The sweep bounds the cache to the
// keys set within about two ttl windows.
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
		// Looked up again: a set may have refreshed the entry since the
		// read lock was released.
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

// sweepLocked drops every entry expired at now. c.mu must be held for
// writing.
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

// invalidateWhere drops every cached entry whose key matches. Used where a
// change affects a known subset of keys that can't be listed up front — e.g.
// every per-map entry for one user, whatever maps those happen to be.
func (c *ttlCache[K, V]) invalidateWhere(match func(K) bool) {
	c.mu.Lock()
	for k := range c.m {
		if match(k) {
			delete(c.m, k)
		}
	}
	c.mu.Unlock()
}

// clear drops every cached entry. Used where a single change can affect an
// unbounded/unenumerable set of keys — e.g. updating a group's permissions
// or per-map grants affects every one of its members, which the cache has
// no cheap way to look up in reverse.
func (c *ttlCache[K, V]) clear() {
	c.mu.Lock()
	c.m = make(map[K]ttlEntry[V])
	c.mu.Unlock()
}
