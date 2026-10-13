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

// EnsureServerUUID makes sure dir contains a server.uuid file holding a
// UUIDv7, generating one and writing it if the file doesn't already exist,
// and returns it. An existing UUIDv7 is left untouched and returned as-is,
// so this is safe — and returns the same value — on every startup.
//
// An existing server.uuid of any other version (instances first started
// before IDs became UUIDv7 got a random v4) is replaced by a fresh UUIDv7,
// and the old value is returned as replaced; replaced is uuid.Nil
// otherwise. The replacement is needed because the server UUID doubles as
// this instance's API key id on its sync remotes, and API keys may only be
// registered under a UUIDv7. It does break sync with every remote this
// instance is already registered on, until an admin there re-registers it
// under the new id, so the caller must tell the operator about it.
func EnsureServerUUID(dir string) (id, replaced uuid.UUID, err error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return uuid.UUID{}, uuid.UUID{}, fmt.Errorf("create keys dir: %w", err)
	}

	path := filepath.Join(dir, FileName)

	existing, err := os.ReadFile(path) //nolint:gosec // G304: dir is a server-operator-supplied startup flag, not request input
	if err == nil {
		id, err := uuid.Parse(strings.TrimSpace(string(existing)))
		if err != nil {
			return uuid.UUID{}, uuid.UUID{}, fmt.Errorf("parse %s: %w", path, err)
		}

		if id.Version() == 7 {
			return id, uuid.UUID{}, nil
		}

		replaced = id
	} else if !os.IsNotExist(err) {
		return uuid.UUID{}, uuid.UUID{}, fmt.Errorf("read %s: %w", path, err)
	}

	id = uuid.Must(uuid.NewV7())

	if err := writeFileAtomic(path, []byte(id.String()+"\n")); err != nil {
		return uuid.UUID{}, uuid.UUID{}, fmt.Errorf("write %s: %w", path, err)
	}

	return id, replaced, nil
}

// writeFileAtomic writes data to a temporary file next to path and renames
// it into place, so a crash mid-write can never leave path empty or
// truncated — which would make the next startup fail to parse it (or, when
// replacing a legacy ID, lose both the old and the new one).
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}

	defer os.Remove(tmp.Name()) //nolint:errcheck // best effort: after a successful rename the file is already gone

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	// CreateTemp creates the file 0600; an instance identifier is meant to be
	// readable, not a secret.
	if err := os.Chmod(tmp.Name(), 0o644); err != nil { //nolint:gosec // G302: see above
		return err
	}

	return os.Rename(tmp.Name(), path)
}
