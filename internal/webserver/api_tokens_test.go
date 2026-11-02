package webserver

import (
	"errors"
	"strings"
	"testing"
	"time"

	"nilswitt.dev/tileserve-go/internal/store"
)

func TestValidateTokenNameAndExpiry(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)

	tests := []struct {
		name      string
		input     string
		expiresAt *time.Time
		wantName  string
		wantErr   error
	}{
		{name: "trimmed name without expiry", input: "  ci  ", wantName: "ci"},
		{name: "future expiry", input: "ci", expiresAt: &future, wantName: "ci"},
		{name: "blank name", input: "   ", wantErr: errTokenNameRequired},
		{name: "name at the limit", input: strings.Repeat("ä", maxTokenNameLen), wantName: strings.Repeat("ä", maxTokenNameLen)},
		{name: "name over the limit", input: strings.Repeat("a", maxTokenNameLen+1), wantErr: errTokenNameTooLong},
		{name: "expiry now", input: "ci", expiresAt: &now, wantErr: errTokenExpiryPast},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := validateTokenNameAndExpiry(tt.input, tt.expiresAt, now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}

			if tt.wantErr == nil && got != tt.wantName {
				t.Errorf("name = %q, want %q", got, tt.wantName)
			}
		})
	}
}

func TestDescribeAPIToken(t *testing.T) {
	t.Parallel()

	expiry := time.Date(2027, 1, 2, 3, 4, 5, 0, time.FixedZone("CET", 3600))

	tests := []struct {
		name     string
		rec      store.APITokenRecord
		expected string
	}{
		{name: "never expires", rec: store.APITokenRecord{Name: "ci"}, expected: `name="ci" expiresAt=never`},
		{name: "expiry in utc", rec: store.APITokenRecord{Name: "ci", ExpiresAt: &expiry}, expected: `name="ci" expiresAt=2027-01-02T02:04:05Z`},
		{name: "name can't spoof fields", rec: store.APITokenRecord{Name: `x" expiresAt=never`}, expected: `name="x\" expiresAt=never" expiresAt=never`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := describeAPIToken(tt.rec); got != tt.expected {
				t.Errorf("describeAPIToken() = %q, want %q", got, tt.expected)
			}
		})
	}
}
