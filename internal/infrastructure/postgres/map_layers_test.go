package postgres

import (
	"strings"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/domain"
)

func TestValidLayerName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "plain", input: "routes", want: true},
		{name: "spaces inside", input: "Evacuation routes", want: true},
		{name: "unicode", input: "Straßenzüge 東京", want: true},
		{name: "max length", input: strings.Repeat("a", domain.MaxLayerNameRunes), want: true},
		{name: "max length in multibyte runes", input: strings.Repeat("ü", domain.MaxLayerNameRunes), want: true},
		{name: "empty", input: "", want: false},
		{name: "only whitespace", input: "   ", want: false},
		{name: "leading space", input: " routes", want: false},
		{name: "trailing space", input: "routes ", want: false},
		{name: "too long", input: strings.Repeat("a", domain.MaxLayerNameRunes+1), want: false},
		{name: "slash", input: "a/b", want: false},
		{name: "dot", input: ".", want: false},
		{name: "double dot", input: "..", want: false},
		{name: "newline inside", input: "a\nb", want: false},
		{name: "nul byte", input: "a\x00b", want: false},
		{name: "invalid utf8", input: "a\xffb", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := domain.ValidLayerName(tc.input); got != tc.want {
				t.Fatalf("ValidLayerName(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestNormalizeLayerColor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "lower case", input: "#1976d2", want: "#1976d2"},
		{name: "upper case is lowered", input: "#1976D2", want: "#1976d2"},
		{name: "empty", input: "", wantErr: true},
		{name: "no hash", input: "1976d2", wantErr: true},
		{name: "short form", input: "#fff", wantErr: true},
		{name: "with alpha", input: "#1976d2ff", wantErr: true},
		{name: "not hex", input: "#19g6d2", wantErr: true},
		{name: "named color", input: "red", wantErr: true},
		{name: "surrounding whitespace", input: " #1976d2", wantErr: true},
		{name: "trailing newline", input: "#1976d2\n", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := domain.NormalizeLayerColor(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NormalizeLayerColor(%q) error = %v, wantErr %v", tc.input, err, tc.wantErr)
			}

			if got != tc.want {
				t.Fatalf("NormalizeLayerColor(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
