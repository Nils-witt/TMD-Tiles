package postgres

import "testing"

func TestPermissionsGrantsAllVersions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		perms Permissions
		want  bool
	}{
		{name: "no permissions", perms: Permissions{}, want: false},
		{name: "create only", perms: Permissions{CanCreate: true}, want: false},
		{name: "view all maps only", perms: Permissions{CanViewAll: true}, want: false},
		{name: "view all versions", perms: Permissions{CanViewAllVersions: true}, want: true},
		{name: "admin", perms: Permissions{IsAdmin: true}, want: true},
		{name: "edit", perms: Permissions{CanEdit: true}, want: true},
		{name: "delete", perms: Permissions{CanDelete: true}, want: true},
		{name: "edit geo objects", perms: Permissions{CanEditGeoObjects: true}, want: true},
		{name: "delete geo objects", perms: Permissions{CanDeleteGeoObjects: true}, want: true},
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
	if !(Permissions{CanViewAllVersions: true}).GrantsMapVisibility() {
		t.Fatal("CanViewAllVersions should grant map visibility")
	}

	if (Permissions{CanCreate: true}).GrantsMapVisibility() {
		t.Fatal("CanCreate alone should not grant map visibility")
	}
}

func TestMapPermissionGrants(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		mp          MapPermission
		wantVisible bool
		wantAllVers bool
	}{
		{name: "no grant", mp: MapPermission{}},
		{name: "view only sees the map, not other versions", mp: MapPermission{CanView: true}, wantVisible: true},
		{name: "view all versions", mp: MapPermission{CanViewAllVersions: true}, wantVisible: true, wantAllVers: true},
		{name: "edit", mp: MapPermission{CanEdit: true}, wantVisible: true, wantAllVers: true},
		{name: "delete", mp: MapPermission{CanDelete: true}, wantVisible: true, wantAllVers: true},
		{name: "edit geo objects", mp: MapPermission{CanEditGeoObjects: true}, wantVisible: true, wantAllVers: true},
		{name: "delete geo objects", mp: MapPermission{CanDeleteGeoObjects: true}, wantVisible: true, wantAllVers: true},
		{name: "view plus view all versions", mp: MapPermission{CanView: true, CanViewAllVersions: true}, wantVisible: true, wantAllVers: true},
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
