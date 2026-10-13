package webserver

import (
	"errors"
	"testing"
)

func TestParseAPIKeyID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		id      string
		wantErr error
	}{
		{"v7", "019a1b2c-3d4e-7f80-9a1b-2c3d4e5f6a7b", nil},
		{"v7 uppercase", "019A1B2C-3D4E-7F80-9A1B-2C3D4E5F6A7B", nil},
		{"v4", "6f1c2a3b-4d5e-4f60-8a1b-2c3d4e5f6a7b", errAPIKeyIDNotV7},
		{"v1", "c232ab00-9414-11ec-b3c8-9f6bdeced846", errAPIKeyIDNotV7},
		{"nil uuid", "00000000-0000-0000-0000-000000000000", errAPIKeyIDNotV7},
		{"v7 nibble with non-RFC variant", "019a1b2c-3d4e-7f80-ca1b-2c3d4e5f6a7b", errAPIKeyIDNotV7},
		{"not a uuid", "not-a-uuid", errAPIKeyIDInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			id, err := parseAPIKeyID(tt.id)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("parseAPIKeyID(%q) error = %v, want %v", tt.id, err, tt.wantErr)
			}

			if tt.wantErr == nil && id.Version() != 7 {
				t.Errorf("parseAPIKeyID(%q) = %s, want a version 7 uuid", tt.id, id)
			}
		})
	}
}
