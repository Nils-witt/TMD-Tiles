package store

import (
	"crypto/rand"
	"crypto/sha3"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// Opaque tokens (MCP and API tokens) are a prefix plus random bytes. Only
// their digest is stored.
const (
	opaqueTokenBytes = 32
	// opaqueTokenHintLen trailing characters stay in clear so owners can tell
	// their tokens apart.
	opaqueTokenHintLen = 4
)

func newOpaqueToken(prefix string) (string, error) {
	buf := make([]byte, opaqueTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}

	return prefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// hashOpaqueToken uses a fast hash: that is enough for 256 random bits, and it
// allows exact-match lookup.
func hashOpaqueToken(token string) string {
	sum := sha3.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// opaqueTokenHint expects token to be one newOpaqueToken made with prefix.
func opaqueTokenHint(prefix, token string) string {
	return prefix + "…" + token[len(token)-opaqueTokenHintLen:]
}
