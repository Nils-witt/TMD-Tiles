package store

import (
	"slices"
	"testing"
)

func TestListLocalUsernames(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	local := mustCreateUser(t, s, Permissions{})
	oidcUser, _ := mustCreateOIDCUser(t, s)

	if err := s.EnsureSyncUser(t.Context()); err != nil {
		t.Fatalf("EnsureSyncUser: %v", err)
	}

	got, err := s.ListLocalUsernames(t.Context())
	if err != nil {
		t.Fatalf("ListLocalUsernames: %v", err)
	}

	tests := []struct {
		name     string
		username string
		want     bool
	}{
		{name: "local account is listed", username: local, want: true},
		{name: "OIDC account is not listed", username: oidcUser, want: false},
		{name: "sync account is not listed", username: SyncUsername, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if listed := slices.Contains(got, tt.username); listed != tt.want {
				t.Errorf("ListLocalUsernames() contains %q = %v, want %v", tt.username, listed, tt.want)
			}
		})
	}
}
