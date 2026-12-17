package domain

import "testing"

func TestPermissionsEffective(t *testing.T) {
	t.Parallel()

	all := Permissions{
		CanCreate:           true,
		CanEdit:             true,
		CanDelete:           true,
		CanEditGeoObjects:   true,
		CanDeleteGeoObjects: true,
		CanViewAll:          true,
		CanViewAllVersions:  true,
		IsAdmin:             true,
	}

	tests := []struct {
		name string
		in   Permissions
		want Permissions
	}{
		{name: "none", in: Permissions{}, want: Permissions{}},
		{name: "non-admin keeps its flags", in: Permissions{CanCreate: true, CanViewAll: true}, want: Permissions{CanCreate: true, CanViewAll: true}},
		{name: "admin alone gets every flag", in: Permissions{IsAdmin: true}, want: all},
		{name: "admin with some flags gets every flag", in: Permissions{IsAdmin: true, CanEdit: true}, want: all},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.in.Effective(); got != tt.want {
				t.Errorf("Effective() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
