package config

import (
	"bufio"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"
)

// exampleVar matches a set or commented-out variable in .env.example.
var exampleVar = regexp.MustCompile(`^#?([A-Z][A-Z0-9_]*)=`)

// TestEnvExampleListsEveryVariable keeps .env.example and Config in step.
func TestEnvExampleListsEveryVariable(t *testing.T) {
	t.Parallel()

	f, err := os.Open("../../.env.example")
	if err != nil {
		t.Fatalf("open .env.example: %v", err)
	}

	defer func() { _ = f.Close() }()

	var listed []string

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if m := exampleVar.FindStringSubmatch(scanner.Text()); m != nil {
			listed = append(listed, m[1])
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("read .env.example: %v", err)
	}

	params, err := env.GetFieldParams(&Config{})
	if err != nil {
		t.Fatalf("field params: %v", err)
	}

	var known []string

	for _, p := range params {
		known = append(known, p.Key)

		if !slices.Contains(listed, p.Key) {
			t.Errorf(".env.example lacks %s", p.Key)
		}
	}

	for _, key := range listed {
		if !slices.Contains(known, key) && !strings.HasPrefix(key, "TEST_") {
			t.Errorf(".env.example lists %s, which Config doesn't read", key)
		}
	}
}
