package store

import (
	"strings"
	"testing"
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
		{name: "max length", input: strings.Repeat("a", MaxLayerNameRunes), want: true},
		{name: "max length in multibyte runes", input: strings.Repeat("ü", MaxLayerNameRunes), want: true},
		{name: "empty", input: "", want: false},
		{name: "only whitespace", input: "   ", want: false},
		{name: "leading space", input: " routes", want: false},
		{name: "trailing space", input: "routes ", want: false},
		{name: "too long", input: strings.Repeat("a", MaxLayerNameRunes+1), want: false},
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

			if got := ValidLayerName(tc.input); got != tc.want {
				t.Fatalf("ValidLayerName(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}
