package postgres

import (
	"testing"
	"testing/synctest"
	"time"
)

const testTTL = time.Minute

func TestTTLCache_Get(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		wait    time.Duration
		wantOK  bool
		wantLen int
	}{
		{"fresh entry is returned", testTTL - time.Second, true, 1},
		{"expired entry is missed and dropped", testTTL + time.Second, false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				c := newTTLCache[string, int](testTTL)
				c.set("a", 1)

				time.Sleep(tt.wait)

				if v, ok := c.get("a"); ok != tt.wantOK || (ok && v != 1) {
					t.Errorf("get() = %v, %v, want 1, %v", v, ok, tt.wantOK)
				}

				if len(c.m) != tt.wantLen {
					t.Errorf("len(m) = %d, want %d", len(c.m), tt.wantLen)
				}
			})
		})
	}
}

func TestTTLCache_SetSweepsExpiredEntries(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newTTLCache[string, int](testTTL)
		c.set("old", 1) // also schedules the next sweep, one ttl from now

		time.Sleep(testTTL / 2)
		c.set("mid", 2) // before the next sweep is due: nothing is dropped

		if len(c.m) != 2 {
			t.Fatalf("len(m) = %d before the sweep is due, want 2", len(c.m))
		}

		time.Sleep(testTTL/2 + time.Second)
		c.set("new", 3) // sweeps: "old" has expired, "mid" hasn't

		if _, ok := c.m["old"]; ok || len(c.m) != 2 {
			t.Errorf("keys after the sweep = %v, want mid and new", keys(c.m))
		}
	})
}

func TestTTLCache_ExpiredGetKeepsRefreshedEntry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		c := newTTLCache[string, int](testTTL)
		c.set("a", 1)

		time.Sleep(testTTL + time.Second)
		c.set("a", 2) // refreshed after expiring, before anyone read it

		if v, ok := c.get("a"); !ok || v != 2 {
			t.Errorf("get() = %v, %v, want 2, true", v, ok)
		}
	})
}

func keys[K comparable, V any](m map[K]V) []K {
	ks := make([]K, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}

	return ks
}
