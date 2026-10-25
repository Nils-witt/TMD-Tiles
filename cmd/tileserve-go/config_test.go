package main

import (
	"io/fs"
	"net"
	"testing"
	"time"

	"nilswitt.dev/tileserve-go/internal/store"
)

func TestParseFileMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    fs.FileMode
		wantErr bool
	}{
		{name: "leading zero", raw: "0644", want: 0o644},
		{name: "no leading zero", raw: "644", want: 0o644},
		{name: "go octal prefix", raw: "0o640", want: 0o640},
		{name: "surrounding blanks", raw: " 0600 ", want: 0o600},
		{name: "every permission bit", raw: "0777", want: 0o777},
		{name: "empty", raw: "", wantErr: true},
		{name: "not octal", raw: "999", wantErr: true},
		{name: "not a number", raw: "abc", wantErr: true},
		{name: "sticky bit", raw: "01000", wantErr: true},
		{name: "setuid", raw: "4755", wantErr: true},
		{name: "negative", raw: "-644", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseFileMode(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Errorf("parseFileMode(%q) = %#o; want an error", tt.raw, got)
				}

				return
			}

			if err != nil {
				t.Fatalf("parseFileMode(%q) error = %v", tt.raw, err)
			}

			if got != tt.want {
				t.Errorf("parseFileMode(%q) = %#o; want %#o", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseSessionLifetimes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		maxRaw  string
		idleRaw string
		want    store.SessionLifetimes
		wantErr bool
	}{
		{name: "defaults", maxRaw: "168h", idleRaw: "24h", want: store.DefaultSessionLifetimes},
		{name: "minutes", maxRaw: "90m", idleRaw: "30m", want: store.SessionLifetimes{Max: 90 * time.Minute, Idle: 30 * time.Minute}},
		{name: "idle longer than max", maxRaw: "1h", idleRaw: "2h", wantErr: true},
		{name: "days are not a go duration", maxRaw: "7d", idleRaw: "24h", wantErr: true},
		{name: "empty idle", maxRaw: "168h", idleRaw: "", wantErr: true},
		{name: "zero max", maxRaw: "0s", idleRaw: "0s", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseSessionLifetimes(tt.maxRaw, tt.idleRaw)
			if tt.wantErr {
				if err == nil {
					t.Errorf("parseSessionLifetimes(%q, %q) = %+v; want an error", tt.maxRaw, tt.idleRaw, got)
				}

				return
			}

			if err != nil {
				t.Fatalf("parseSessionLifetimes(%q, %q) error = %v", tt.maxRaw, tt.idleRaw, err)
			}

			if got != tt.want {
				t.Errorf("parseSessionLifetimes(%q, %q) = %+v; want %+v", tt.maxRaw, tt.idleRaw, got, tt.want)
			}
		})
	}
}

func TestParseSubnets(t *testing.T) {
	t.Parallel()

	t.Run("empty string yields no subnets", func(t *testing.T) {
		t.Parallel()

		got, err := parseSubnets("")
		if err != nil {
			t.Fatalf("parseSubnets() error = %v", err)
		}

		if len(got) != 0 {
			t.Errorf("parseSubnets() = %v, want empty", got)
		}
	})

	t.Run("blank entries are skipped", func(t *testing.T) {
		t.Parallel()

		got, err := parseSubnets(" , 10.0.0.0/8 , ")
		if err != nil {
			t.Fatalf("parseSubnets() error = %v", err)
		}

		if len(got) != 1 || got[0].String() != "10.0.0.0/8" {
			t.Errorf("parseSubnets() = %v, want [10.0.0.0/8]", got)
		}
	})

	t.Run("multiple valid CIDRs", func(t *testing.T) {
		t.Parallel()

		got, err := parseSubnets("10.0.0.0/8,192.168.1.0/24")
		if err != nil {
			t.Fatalf("parseSubnets() error = %v", err)
		}

		if len(got) != 2 {
			t.Fatalf("parseSubnets() returned %d subnets, want 2", len(got))
		}

		if !got[0].Contains(net.ParseIP("10.1.2.3")) {
			t.Errorf("first subnet %v should contain 10.1.2.3", got[0])
		}

		if !got[1].Contains(net.ParseIP("192.168.1.42")) {
			t.Errorf("second subnet %v should contain 192.168.1.42", got[1])
		}
	})

	t.Run("invalid CIDR returns an error", func(t *testing.T) {
		t.Parallel()

		if _, err := parseSubnets("not-a-cidr"); err == nil {
			t.Fatal("parseSubnets() error = nil, want error for invalid CIDR")
		}
	})
}

func TestParseSubnetsBareIPs(t *testing.T) {
	t.Parallel()

	got, err := parseSubnets("10.0.0.1,::1")
	if err != nil {
		t.Fatalf("parseSubnets() error = %v", err)
	}

	if len(got) != 2 || got[0].String() != "10.0.0.1/32" || got[1].String() != "::1/128" {
		t.Fatalf("parseSubnets() = %v, want [10.0.0.1/32 ::1/128]", got)
	}

	if got[0].Contains(net.ParseIP("10.0.0.2")) {
		t.Errorf("subnet %v should not contain 10.0.0.2", got[0])
	}
}
