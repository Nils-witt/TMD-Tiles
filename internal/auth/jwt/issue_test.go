package jwt

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestIssueLoginTokenExpiry(t *testing.T) {
	t.Parallel()

	secret := []byte("test-secret")

	tests := []struct {
		name             string
		sessionExpiresIn time.Duration
		wantExpiresIn    time.Duration
	}{
		{name: "session outlives the token", sessionExpiresIn: 24 * time.Hour, wantExpiresIn: defaultTokenTTL},
		{name: "session ends first", sessionExpiresIn: 10 * time.Minute, wantExpiresIn: 10 * time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			now := time.Now()

			raw, err := IssueLoginToken(secret, "alice", uuid.New(), now.Add(tt.sessionExpiresIn))
			if err != nil {
				t.Fatalf("IssueLoginToken: %v", err)
			}

			claims := &loginClaims{}
			if _, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return secret, nil }); err != nil {
				t.Fatalf("parse issued token: %v", err)
			}

			got := claims.ExpiresAt.Sub(now)
			if got < tt.wantExpiresIn-time.Second || got > tt.wantExpiresIn+time.Second {
				t.Errorf("token expires in %s, want %s", got, tt.wantExpiresIn)
			}
		})
	}
}
