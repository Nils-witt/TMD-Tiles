package postgres

import "testing"

func TestEnsureServiceAccount(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	owner := "service:" + uniqueName("ci")

	first, err := s.EnsureServiceAccount(t.Context(), owner, "admin")
	if err != nil {
		t.Fatalf("EnsureServiceAccount: %v", err)
	}

	again, err := s.EnsureServiceAccount(t.Context(), owner, "admin")
	if err != nil {
		t.Fatalf("EnsureServiceAccount again: %v", err)
	}

	if first.Username != owner || first.OIDCSubject != owner || again.ID != first.ID || first.IsAdmin || first.CanViewAll {
		t.Errorf("got %+v then %+v, want one account %s without rights", first, again, owner)
	}

	if username, err := s.FindUserByOIDCSubject(t.Context(), owner); err != nil || username != owner {
		t.Errorf("FindUserByOIDCSubject = %q, %v; want %s", username, err, owner)
	}
}
