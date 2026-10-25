package httputil

import (
	"errors"
	"testing"
)

func TestValidateBaseURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		raw       string
		allowHTTP bool
		wantErr   bool
	}{
		{name: "https", raw: "https://tiles.example.com"},
		{name: "https with port and path", raw: "https://tiles.example.com:8443/base/"},
		{name: "https ipv6", raw: "https://[2001:db8::1]:8443"},
		{name: "http refused by default", raw: "http://tiles.internal", wantErr: true},
		{name: "http allowed by flag", raw: "http://tiles.internal:8085", allowHTTP: true},
		{name: "other scheme", raw: "ftp://tiles.example.com", allowHTTP: true, wantErr: true},
		{name: "relative", raw: "tiles.example.com", wantErr: true},
		{name: "empty", raw: "", wantErr: true},
		{name: "no host", raw: "https:///path", wantErr: true},
		{name: "port only", raw: "https://:8443", wantErr: true},
		{name: "credentials", raw: "https://admin@tiles.example.com", wantErr: true},
		{name: "query", raw: "https://tiles.example.com/?token=x", wantErr: true},
		{name: "empty query", raw: "https://tiles.example.com/?", wantErr: true},
		{name: "fragment", raw: "https://tiles.example.com/#x", wantErr: true},
		{name: "control character", raw: "https://tiles.example.com/\n", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := ValidateBaseURL(tt.raw, tt.allowHTTP)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateBaseURL(%q, %v) error = %v, wantErr %v", tt.raw, tt.allowHTTP, err, tt.wantErr)
			}

			if err != nil && !errors.Is(err, ErrInvalidBaseURL) {
				t.Errorf("error %v isn't ErrInvalidBaseURL", err)
			}
		})
	}
}
