package store

import (
	"context"
	"testing"
	"time"

	"nilswitt.dev/tileserve-go/internal/logout"
)

func TestProviderLogouts(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := t.Context()
	// The database is shared by reruns, so these logouts are unique and
	// issued far in the future, where no other test's logouts are.
	now := time.Now().Add(1000 * 24 * time.Hour).UTC().Truncate(time.Microsecond)
	l := logout.Logout{ID: uniqueName("logout"), Issuer: "https://idp/", Subject: "alice", SID: "s1", IssuedAt: now, Origin: "tiles"}

	if added, err := s.AddProviderLogout(ctx, l, true); err != nil || !added {
		t.Fatalf("AddProviderLogout = %v, %v", added, err)
	}

	if added, err := s.AddProviderLogout(ctx, l, true); err != nil || added {
		t.Fatalf("AddProviderLogout again = %v, %v; want not added", added, err)
	}

	received := logout.Logout{ID: uniqueName("logout"), Issuer: "https://idp/", SID: "s2", IssuedAt: now.Add(time.Second), Origin: "api"}
	if _, err := s.AddProviderLogout(ctx, received, false); err != nil {
		t.Fatal(err)
	}

	assertOutbox(t, s, l.ID, received.ID)
	assertSince(t, s, l)

	if err := s.DeleteProviderLogoutsBefore(ctx, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if list, err := s.ProviderLogoutsSince(ctx, now.Add(-time.Second)); err != nil || len(list) != 0 {
		t.Fatalf("after DeleteProviderLogoutsBefore: %+v, %v", list, err)
	}
}

// assertOutbox checks that only the logout to announce is unannounced, until
// it is marked announced.
func assertOutbox(t *testing.T, s *Store, toAnnounce, received string) {
	t.Helper()

	if !containsLogout(t, s.UnannouncedProviderLogouts, toAnnounce) || containsLogout(t, s.UnannouncedProviderLogouts, received) {
		t.Fatal("UnannouncedProviderLogouts lists the wrong logouts")
	}

	if err := s.MarkProviderLogoutAnnounced(t.Context(), toAnnounce); err != nil {
		t.Fatal(err)
	}

	if containsLogout(t, s.UnannouncedProviderLogouts, toAnnounce) {
		t.Fatal("an announced logout is still unannounced")
	}
}

func assertSince(t *testing.T, s *Store, want logout.Logout) {
	t.Helper()

	list, err := s.ProviderLogoutsSince(t.Context(), want.IssuedAt.Add(-time.Second))
	if err != nil {
		t.Fatal(err)
	}

	for _, got := range list {
		if got.ID == want.ID {
			if got.Subject != want.Subject || got.SID != want.SID || !got.IssuedAt.Equal(want.IssuedAt) || got.Origin != want.Origin {
				t.Fatalf("ProviderLogoutsSince returned %+v, want %+v", got, want)
			}

			return
		}
	}

	t.Fatalf("ProviderLogoutsSince lacks %s", want.ID)
}

func containsLogout(t *testing.T, list func(ctx context.Context) ([]logout.Logout, error), id string) bool {
	t.Helper()

	logouts, err := list(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, l := range logouts {
		if l.ID == id {
			return true
		}
	}

	return false
}
