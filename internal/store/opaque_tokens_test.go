package store

import (
	"strings"
	"testing"
)

func TestNewOpaqueToken(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		prefix string
	}{
		{name: "mcp token", prefix: MCPTokenPrefix},
		{name: "api token", prefix: APITokenPrefix},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, err := newOpaqueToken(tt.prefix)
			if err != nil {
				t.Fatalf("newOpaqueToken: %v", err)
			}

			b, err := newOpaqueToken(tt.prefix)
			if err != nil {
				t.Fatalf("newOpaqueToken: %v", err)
			}

			if !strings.HasPrefix(a, tt.prefix) {
				t.Errorf("token %q lacks prefix %q", a, tt.prefix)
			}

			// 32 random bytes are 43 unpadded base64 characters.
			if got, want := len(a), len(tt.prefix)+43; got != want {
				t.Errorf("token length = %d, want %d", got, want)
			}

			if a == b {
				t.Error("two tokens are identical")
			}
		})
	}
}

func TestHashOpaqueToken(t *testing.T) {
	t.Parallel()

	const token = APITokenPrefix + "abc"

	if got, again := hashOpaqueToken(token), hashOpaqueToken(token); got != again {
		t.Error("hash isn't deterministic")
	}

	if hashOpaqueToken(token) == hashOpaqueToken(token+"d") {
		t.Error("different tokens hash alike")
	}

	if strings.Contains(hashOpaqueToken(token), "abc") {
		t.Error("hash contains the token")
	}
}

func TestOpaqueTokenHint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		prefix   string
		expected string
	}{
		{name: "mcp token", prefix: MCPTokenPrefix, expected: MCPTokenPrefix + "…wxyz"},
		{name: "api token", prefix: APITokenPrefix, expected: APITokenPrefix + "…wxyz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := opaqueTokenHint(tt.prefix, tt.prefix+"0123456789wxyz"); got != tt.expected {
				t.Errorf("opaqueTokenHint() = %q, want %q", got, tt.expected)
			}
		})
	}
}
