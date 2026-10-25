package main

import (
	"errors"
	"strings"
	"testing"

	"nilswitt.dev/tileserve-go/internal/secrets"
)

func TestLoadJWTSecret(t *testing.T) {
	t.Parallel()

	longSecret := strings.Repeat("s", secrets.MinJWTSecretLength)

	tests := []struct {
		name       string
		configured string
		want       string
		wantErr    error
	}{
		{name: "configured secret is used as is", configured: longSecret, want: longSecret},
		{name: "short configured secret is refused", configured: "changeme", wantErr: secrets.ErrJWTSecretTooShort},
		{name: "no configured secret generates one"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := loadJWTSecret(tt.configured, t.TempDir())
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("loadJWTSecret() error = %v, want %v", err, tt.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("loadJWTSecret() error = %v", err)
			}

			if tt.want != "" && string(got) != tt.want {
				t.Errorf("loadJWTSecret() = %q, want %q", got, tt.want)
			}

			if err := secrets.ValidateJWTSecret(got); err != nil {
				t.Errorf("loadJWTSecret() returned an invalid secret: %v", err)
			}
		})
	}
}
