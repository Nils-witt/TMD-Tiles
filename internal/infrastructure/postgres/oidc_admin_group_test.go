package postgres

import (
	"context"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestEnsureOIDCAdminGroup(t *testing.T) {
	t.Parallel()

	s := newTestStore(t)
	ctx := context.Background()
	claim := uniqueName("tileserve-admins")

	changed, err := s.EnsureOIDCAdminGroup(ctx, claim)
	if err != nil {
		t.Fatalf("EnsureOIDCAdminGroup: %v", err)
	}

	if !changed {
		t.Error("first EnsureOIDCAdminGroup reported no change")
	}

	changed, err = s.EnsureOIDCAdminGroup(ctx, claim)
	if err != nil {
		t.Fatalf("EnsureOIDCAdminGroup (again): %v", err)
	}

	if changed {
		t.Error("second EnsureOIDCAdminGroup reported a change, want idempotent")
	}

	member := mustCreateUser(t, s, domain.Permissions{})
	if err := s.SyncGroupMembershipByOIDCClaims(ctx, member, []string{claim}); err != nil {
		t.Fatalf("SyncGroupMembershipByOIDCClaims: %v", err)
	}

	if !mustGetPermissions(t, s, member).IsAdmin {
		t.Error("member of the OIDC admin group is not admin")
	}

	// Leaving the group in the IdP revokes admin at the next sync.
	if err := s.SyncGroupMembershipByOIDCClaims(ctx, member, []string{uniqueName("other")}); err != nil {
		t.Fatalf("SyncGroupMembershipByOIDCClaims (leave): %v", err)
	}

	if mustGetPermissions(t, s, member).IsAdmin {
		t.Error("user who left the OIDC admin group is still admin")
	}
}
