package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"nilswitt.dev/tileserve-go/internal/secrets"
	"nilswitt.dev/tileserve-go/internal/store"
)

// legacyDefaultSeedPassword was -seed-password's default before the seed
// account got a generated password.
const legacyDefaultSeedPassword = "admin"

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

// seedAccount creates the seed account if it doesn't exist yet, with password
// or, if that is empty, a generated one written to keysDir for the operator.
// For an existing account it only warns if it still has the old default
// password.
func seedAccount(ctx context.Context, st *store.Store, username, password, keysDir string) error {
	exists, err := st.UserExists(ctx, username)
	if err != nil {
		return err
	}

	if exists {
		return warnLegacyDefaultPassword(ctx, st, username)
	}

	if password != "" {
		_, err := st.SeedUser(ctx, username, password)
		return err
	}

	return seedWithGeneratedPassword(ctx, st, username, keysDir)
}

// seedWithGeneratedPassword writes the password file before creating the
// account, so a failure can't leave an account whose password nobody knows.
func seedWithGeneratedPassword(ctx context.Context, st *store.Store, username, keysDir string) error {
	password, err := secrets.GeneratePassword()
	if err != nil {
		return err
	}

	path := filepath.Join(keysDir, secrets.InitialPasswordFileName)
	if err := secrets.WriteFile(path, []byte(password+"\n")); err != nil {
		return err
	}

	created, err := st.SeedUser(ctx, username, password)
	if err != nil || !created {
		// Either the account wasn't created or another instance created it
		// first, so this password was never set.
		_ = os.Remove(path)

		return err
	}

	slog.Warn("created the seed account with a generated password; sign in, change it, then delete the file",
		"username", username, "password_file", path)

	return nil
}

func warnLegacyDefaultPassword(ctx context.Context, st *store.Store, username string) error {
	err := st.Authenticate(ctx, username, legacyDefaultSeedPassword)
	if errors.Is(err, store.ErrInvalidCredentials) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("check seed account password: %w", err)
	}

	slog.Warn("the seed account still has the old default password; change it now", "username", username)

	return nil
}
