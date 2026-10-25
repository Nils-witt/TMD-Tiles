package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateJWTSecret(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		secret  string
		wantErr bool
	}{
		{name: "empty", secret: "", wantErr: true},
		{name: "short", secret: "changeme", wantErr: true},
		{name: "one byte short", secret: strings.Repeat("a", MinJWTSecretLength-1), wantErr: true},
		{name: "exactly the minimum", secret: strings.Repeat("a", MinJWTSecretLength)},
		{name: "longer", secret: strings.Repeat("a", 2*MinJWTSecretLength)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := ValidateJWTSecret([]byte(tt.secret))
			if tt.wantErr != errors.Is(err, ErrJWTSecretTooShort) {
				t.Errorf("ValidateJWTSecret(%d bytes) = %v, want error %v", len(tt.secret), err, tt.wantErr)
			}
		})
	}
}

func TestEnsureJWTSecret(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "keys")

	first, created, err := EnsureJWTSecret(dir)
	if err != nil {
		t.Fatalf("first EnsureJWTSecret: %v", err)
	}

	if !created {
		t.Error("first EnsureJWTSecret reported an existing secret, want a generated one")
	}

	if err := ValidateJWTSecret(first); err != nil {
		t.Errorf("generated secret: %v", err)
	}

	info, err := os.Stat(filepath.Join(dir, JWTSecretFileName))
	if err != nil {
		t.Fatalf("stat secret file: %v", err)
	}

	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("secret file mode = %#o, want 0600", perm)
	}

	second, created, err := EnsureJWTSecret(dir)
	if err != nil {
		t.Fatalf("second EnsureJWTSecret: %v", err)
	}

	if created {
		t.Error("second EnsureJWTSecret generated a new secret, want the stored one")
	}

	if string(second) != string(first) {
		t.Error("second EnsureJWTSecret returned a different secret")
	}
}

func TestEnsureJWTSecretRejectsShortStoredSecret(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, JWTSecretFileName), []byte("short\n"), 0o600); err != nil {
		t.Fatalf("write secret file: %v", err)
	}

	if _, _, err := EnsureJWTSecret(dir); !errors.Is(err, ErrJWTSecretTooShort) {
		t.Errorf("EnsureJWTSecret with a short stored secret = %v, want ErrJWTSecretTooShort", err)
	}
}

func TestGeneratePassword(t *testing.T) {
	t.Parallel()

	first, err := GeneratePassword()
	if err != nil {
		t.Fatalf("GeneratePassword: %v", err)
	}

	second, err := GeneratePassword()
	if err != nil {
		t.Fatalf("GeneratePassword: %v", err)
	}

	if len(first) < 24 {
		t.Errorf("GeneratePassword() length = %d, want at least 24", len(first))
	}

	if first == second {
		t.Error("two GeneratePassword calls returned the same password")
	}
}
