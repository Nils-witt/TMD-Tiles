package oidc

import (
	"context"
	"testing"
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
