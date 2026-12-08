package postgres

import (
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestPermissionsGrantsAllVersions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		perms domain.Permissions
		want  bool
	}{
		{name: "no permissions", perms: domain.Permissions{}, want: false},
		{name: "create only", perms: domain.Permissions{CanCreate: true}, want: false},
		{name: "view all maps only", perms: domain.Permissions{CanViewAll: true}, want: false},
		{name: "view all versions", perms: domain.Permissions{CanViewAllVersions: true}, want: true},
		{name: "admin", perms: domain.Permissions{IsAdmin: true}, want: true},
		{name: "edit", perms: domain.Permissions{CanEdit: true}, want: true},
		{name: "delete", perms: domain.Permissions{CanDelete: true}, want: true},
		{name: "edit geo objects", perms: domain.Permissions{CanEditGeoObjects: true}, want: true},
		{name: "delete geo objects", perms: domain.Permissions{CanDeleteGeoObjects: true}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.perms.GrantsAllVersions(); got != tc.want {
				t.Fatalf("%+v.GrantsAllVersions() = %v, want %v", tc.perms, got, tc.want)
			}
		})
	}
}

func TestPermissionsGrantsMapVisibilityIncludesAllVersions(t *testing.T) {
	t.Parallel()

	// Seeing a map's other versions implies seeing the map.
	if !(domain.Permissions{CanViewAllVersions: true}).GrantsMapVisibility() {
		t.Fatal("CanViewAllVersions should grant map visibility")
	}

	if (domain.Permissions{CanCreate: true}).GrantsMapVisibility() {
		t.Fatal("CanCreate alone should not grant map visibility")
	}
}

func TestMapPermissionGrants(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		mp          domain.MapPermission
		wantVisible bool
		wantAllVers bool
	}{
		{name: "no grant", mp: domain.MapPermission{}},
		{name: "view only sees the map, not other versions", mp: domain.MapPermission{CanView: true}, wantVisible: true},
		{name: "view all versions", mp: domain.MapPermission{CanViewAllVersions: true}, wantVisible: true, wantAllVers: true},
		{name: "edit", mp: domain.MapPermission{CanEdit: true}, wantVisible: true, wantAllVers: true},
		{name: "delete", mp: domain.MapPermission{CanDelete: true}, wantVisible: true, wantAllVers: true},
		{name: "edit geo objects", mp: domain.MapPermission{CanEditGeoObjects: true}, wantVisible: true, wantAllVers: true},
		{name: "delete geo objects", mp: domain.MapPermission{CanDeleteGeoObjects: true}, wantVisible: true, wantAllVers: true},
		{name: "view plus view all versions", mp: domain.MapPermission{CanView: true, CanViewAllVersions: true}, wantVisible: true, wantAllVers: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.mp.GrantsVisibility(); got != tc.wantVisible {
				t.Errorf("%+v.GrantsVisibility() = %v, want %v", tc.mp, got, tc.wantVisible)
			}

			if got := tc.mp.GrantsAllVersions(); got != tc.wantAllVers {
				t.Errorf("%+v.GrantsAllVersions() = %v, want %v", tc.mp, got, tc.wantAllVers)
			}
		})
	}
}
