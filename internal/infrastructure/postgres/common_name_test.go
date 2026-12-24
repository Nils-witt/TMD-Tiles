package postgres

import (
	"errors"
	"strings"
	"testing"
	"time"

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

func TestFindUserByEmail(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := t.Context()

	user, _ := mustCreateOIDCUser(t, s)
	other, _ := mustCreateOIDCUser(t, s)
	email := uniqueName("mail") + "@example.com"

	check := func(step, commonName, want string) {
		t.Helper()

		got, err := s.FindUserByEmail(ctx, commonName)
		if got != want || errors.Is(err, domain.ErrUserNotFound) != (want == "") {
			t.Errorf("%s: FindUserByEmail(%q) = %q, %v, want %q", step, commonName, got, err, want)
		}
	}
	set := func(username, email string) {
		t.Helper()

		if err := s.SetUserEmail(ctx, username, email); err != nil {
			t.Fatalf("SetUserEmail: %v", err)
		}
	}

	check("before the first sign-in", email, "")
	set(user, email)
	check("exact", email, user)
	check("another case", strings.ToUpper(email), user)
	check("the username is no email", user, "")
	check("empty", "", "")

	set(other, strings.ToUpper(email))
	check("two accounts", email, "")

	set(other, "x"+email)
	check("no longer shared", email, user)
}

func TestDisableUser(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := t.Context()
	at := time.Now().Truncate(time.Second)

	user, subject := mustCreateOIDCUser(t, s)

	check := func(step string, isFound bool) {
		t.Helper()

		if _, err := s.FindUserByCommonName(ctx, user); (err == nil) != isFound {
			t.Errorf("%s: err = %v, want found %v", step, err, isFound)
		}
	}

	check("before", true)

	if err := s.DisableUser(ctx, subject, at); err != nil {
		t.Fatal(err)
	}

	check("disabled", false)

	if err := s.EnableUser(ctx, user, at.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	check("a token from before", false)

	if err := s.EnableUser(ctx, user, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	check("a newer token", true)
}
