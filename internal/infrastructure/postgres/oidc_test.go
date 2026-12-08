package postgres

import (
	"slices"
	"testing"
)

func TestCreateOIDCUserAudited(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	username, subject := mustCreateOIDCUser(t, s)

	if got := userAuditActions(t, s, username); !slices.Equal(got, []string{"provision"}) {
		t.Errorf("audit actions after provisioning = %q, want [provision]", got)
	}

	// A concurrent first login finding the account already linked provisions
	// nothing.
	if _, err := s.CreateOIDCUser(t.Context(), username, "https://idp.example.com", subject); err != nil {
		t.Fatalf("CreateOIDCUser (again): %v", err)
	}

	if got := userAuditActions(t, s, username); len(got) != 1 {
		t.Errorf("audit actions after a repeated provisioning = %q, want one", got)
	}
}

func mustCreateOIDCUser(t *testing.T, s *Store) (username, subject string) {
	t.Helper()

	subject = uniqueName("subject")

	u, err := s.CreateOIDCUser(t.Context(), uniqueName("oidc-user"), "https://idp.example.com", subject)
	if err != nil {
		t.Fatalf("CreateOIDCUser: %v", err)
	}

	return u.Username, subject
}
