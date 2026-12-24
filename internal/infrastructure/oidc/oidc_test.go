package oidc

import (
	"context"
	"testing"
	"time"
)

func TestFirstNonEmpty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		values []string
		want   string
	}{
		{name: "skips empty values", values: []string{"", "", "c"}, want: "c"},
		{name: "first wins", values: []string{"a", "b"}, want: "a"},
		{name: "all empty", values: []string{"", ""}, want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := firstNonEmpty(tc.values...); got != tc.want {
				t.Errorf("firstNonEmpty(%q) = %q, want %q", tc.values, got, tc.want)
			}
		})
	}
}

// fakeEmails records the addresses stored.
type fakeEmails struct {
	Accounts

	stored map[string]string
}

func (f fakeEmails) SetUserEmail(_ context.Context, username, email string) error {
	f.stored[username] = email
	return nil
}

func TestStoreEmail(t *testing.T) {
	t.Parallel()

	const email = "alice@example.com"

	tests := []struct {
		name, email string
		readOnly    bool
		want        string
	}{
		{name: "stored", email: email, want: email},
		{name: "no claim", email: ""},
		{name: "read-only issuer", email: email, readOnly: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			st := fakeEmails{stored: map[string]string{}}
			storeEmail(t.Context(), st, "alice", tc.email, tc.readOnly)

			if got := st.stored["alice"]; got != tc.want {
				t.Errorf("stored %q, want %q", got, tc.want)
			}
		})
	}
}

// fakeEnabler records who was enabled.
type fakeEnabler struct {
	Accounts

	enabled map[string]time.Time
}

func (f fakeEnabler) EnableUser(_ context.Context, username string, issuedAt time.Time) error {
	f.enabled[username] = issuedAt
	return nil
}

func TestEnableUser(t *testing.T) {
	t.Parallel()

	issuedAt := time.Unix(1_800_000_000, 0)
	f := fakeEnabler{enabled: map[string]time.Time{}}

	enableUser(t.Context(), f, "reader", issuedAt, true)
	enableUser(t.Context(), f, "alice", issuedAt, false)

	if len(f.enabled) != 1 || !f.enabled["alice"].Equal(issuedAt) {
		t.Errorf("enabled %v, want only alice: a read-only token has no say", f.enabled)
	}
}
