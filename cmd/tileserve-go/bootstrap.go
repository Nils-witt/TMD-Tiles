package main

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"nilswitt.dev/tileserve-go/internal/secrets"
	"nilswitt.dev/tileserve-go/internal/store"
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

// warnLocalUsers reminds the operator of accounts left over from password
// login, which can no longer sign in and will be removed in a future version.
func warnLocalUsers(ctx context.Context, st *store.Store) {
	usernames, err := st.ListLocalUsernames(ctx)
	if err != nil {
		slog.Error("failed to list local accounts", "error", err)
		return
	}

	if len(usernames) > 0 {
		slog.Warn("local accounts can no longer sign in and will be removed in a future version; move their maps, permissions and keys to OpenID Connect accounts",
			"count", len(usernames), "usernames", usernames)
	}
}
