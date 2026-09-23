// Package serverid ensures this tileserve-go instance has a persistent
// identifier of its own, generated once on first startup and stored under
// the configured keys directory — mirroring internal/serverkey, which
// persists this same instance's RSA key pair the same way.
package serverid

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// FileName is the file EnsureServerUUID reads and writes within the keys
// directory.
const FileName = "server.uuid"

// EnsureServerUUID makes sure dir contains a server.uuid file, generating a
// fresh random UUID and writing it if the file doesn't already exist, and
// returns the UUID either way. An existing server.uuid is left untouched
// and its contents returned as-is, so this is safe — and returns the same
// value — on every startup.
func EnsureServerUUID(dir string) (uuid.UUID, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return uuid.UUID{}, fmt.Errorf("create keys dir: %w", err)
	}

	path := filepath.Join(dir, FileName)

	existing, err := os.ReadFile(path) //nolint:gosec // G304: dir is a server-operator-supplied startup flag, not request input
	if err == nil {
		id, err := uuid.Parse(strings.TrimSpace(string(existing)))
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("parse %s: %w", path, err)
		}

		return id, nil
	} else if !os.IsNotExist(err) {
		return uuid.UUID{}, fmt.Errorf("read %s: %w", path, err)
	}

	id := uuid.New()

	if err := os.WriteFile(path, []byte(id.String()+"\n"), 0o644); err != nil { //nolint:gosec // G306: an instance identifier is meant to be readable, not a secret
		return uuid.UUID{}, fmt.Errorf("write %s: %w", path, err)
	}

	return id, nil
}
