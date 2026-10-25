package main

import (
	"fmt"
	"log/slog"
	"path/filepath"

	"nilswitt.dev/tileserve-go/internal/secrets"
)

// loadJWTSecret returns the configured login JWT secret, refusing a short
// one, or else this instance's generated one from keysDir.
func loadJWTSecret(configured, keysDir string) ([]byte, error) {
	if configured != "" {
		if err := secrets.ValidateJWTSecret([]byte(configured)); err != nil {
			return nil, fmt.Errorf("jwt-secret: %w", err)
		}

		return []byte(configured), nil
	}

	secret, created, err := secrets.EnsureJWTSecret(keysDir)
	if err != nil {
		return nil, fmt.Errorf("ensure jwt secret: %w", err)
	}

	if created {
		slog.Info("generated a jwt secret; when running several instances, give them the same -jwt-secret or keys directory",
			"path", filepath.Join(keysDir, secrets.JWTSecretFileName))
	}

	return secret, nil
}
