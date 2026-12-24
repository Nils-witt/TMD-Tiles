package postgres

import (
	"errors"
	"strings"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestFindUserByCommonName(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := t.Context()

	user, _ := mustCreateOIDCUser(t, s)
	twin, _ := mustCreateOIDCUser(t, s)

	if _, err := s.CreateOIDCUser(ctx, strings.ToUpper(twin), "https://idp.example.com", uniqueName("subject")); err != nil {
		t.Fatalf("CreateOIDCUser: %v", err)
	}

	service := "service:" + uniqueName("cn")
	if _, err := s.EnsureServiceAccount(ctx, service, user); err != nil {
		t.Fatalf("EnsureServiceAccount: %v", err)
	}

	if err := s.EnsureSyncUser(ctx); err != nil {
		t.Fatalf("EnsureSyncUser: %v", err)
	}

	mixedCase := strings.ToUpper(twin[:1]) + twin[1:]

	for _, tt := range []struct {
		name, commonName, want string
	}{
		{"exact", user, user},
		{"another case", strings.ToUpper(user), user},
		{"exact among several", twin, twin},
		{"ambiguous", mixedCase, ""},
		{"unknown", uniqueName("nobody"), ""},
		{"service account", service, ""},
		{"sync account", domain.SyncUsername, ""},
	} {
		// Twice, as the second answer comes from the cache.
		for range 2 {
			got, err := s.FindUserByCommonName(ctx, tt.commonName)
			if got != tt.want || errors.Is(err, domain.ErrUserNotFound) != (tt.want == "") {
				t.Errorf("%s: FindUserByCommonName(%q) = %q, %v, want %q", tt.name, tt.commonName, got, err, tt.want)
			}
		}
	}

	if err := s.DeleteUser(ctx, user); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}

	if got, err := s.FindUserByCommonName(ctx, user); !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("a deleted account is still found: %q, %v", got, err)
	}
}
