// Package secrets creates the secrets this instance generates for itself and
// keeps in the keys directory, next to serverkey's key pair: the login JWT
// signing secret, when none is configured, and the seeded account's initial
// password.
package secrets

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The secrets' file names within the keys directory.
const (
	JWTSecretFileName       = "jwt.secret"
	InitialPasswordFileName = "initial-admin-password"
)

// MinJWTSecretLength is the shortest login JWT secret accepted, in bytes: 256
// bits, the size of an HS256 signature. An empty or short secret would let
// anyone who guesses it sign login tokens for any account.
const MinJWTSecretLength = 32

const (
	jwtSecretRandomBytes = 32
	passwordRandomBytes  = 18
)

// ErrJWTSecretTooShort reports a login JWT secret below MinJWTSecretLength.
var ErrJWTSecretTooShort = fmt.Errorf("secrets: jwt secret must be at least %d bytes", MinJWTSecretLength)

// ValidateJWTSecret returns ErrJWTSecretTooShort for a secret shorter than
// MinJWTSecretLength. It can't tell a long but guessable secret from a random
// one.
func ValidateJWTSecret(secret []byte) error {
	if len(secret) < MinJWTSecretLength {
		return ErrJWTSecretTooShort
	}

	return nil
}

// EnsureJWTSecret returns the login JWT secret in dir's jwt.secret, generating
// it on first startup, and reports whether it did. Instances that share a
// database must share the secret, either through the same keys directory or a
// configured one.
func EnsureJWTSecret(dir string) (secret []byte, created bool, err error) {
	path := filepath.Join(dir, JWTSecretFileName)

	existing, err := os.ReadFile(path) //nolint:gosec // G304: dir is a server-operator-supplied startup flag, not request input
	if err == nil {
		secret = []byte(strings.TrimSpace(string(existing)))
		if err := ValidateJWTSecret(secret); err != nil {
			return nil, false, fmt.Errorf("%s: %w", path, err)
		}

		return secret, false, nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}

	generated, err := randomString(jwtSecretRandomBytes)
	if err != nil {
		return nil, false, err
	}

	if err := WriteFile(path, []byte(generated+"\n")); err != nil {
		return nil, false, err
	}

	return []byte(generated), true, nil
}

// GeneratePassword returns a random password with 144 bits of entropy.
func GeneratePassword() (string, error) {
	return randomString(passwordRandomBytes)
}

// WriteFile writes data to path, creating its directory, readable by the
// owner only. It renames a temporary file into place, so a crash can't leave
// path empty or truncated.
func WriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	// CreateTemp creates the file with mode 0600.
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", path, err)
	}

	defer os.Remove(tmp.Name()) //nolint:errcheck // best effort: after a successful rename the file is already gone

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

func randomString(randomBytes int) (string, error) {
	buf := make([]byte, randomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random secret: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}
