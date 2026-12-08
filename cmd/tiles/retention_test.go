package main

import (
	"testing"
	"time"
)

func TestParseAuditLogRetention(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    time.Duration
		wantErr bool
	}{
		{name: "default", raw: "8760h", want: 365 * 24 * time.Hour},
		{name: "keep forever", raw: "0", want: 0},
		{name: "negative", raw: "-1h", wantErr: true},
		{name: "days are not a go duration", raw: "365d", wantErr: true},
		{name: "empty", raw: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseAuditLogRetention(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseAuditLogRetention(%q) error = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("parseAuditLogRetention(%q) = %s, want %s", tt.raw, got, tt.want)
			}
		})
	}
}
