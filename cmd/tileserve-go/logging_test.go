package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestNewLogger(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		format    string
		level     string
		wantErr   bool
		wantDebug bool
		check     func(t *testing.T, line string)
	}{
		{
			name: "text", format: logFormatText, level: "info",
			check: func(t *testing.T, line string) {
				t.Helper()

				if !strings.Contains(line, "level=INFO") || !strings.Contains(line, "map_id=m1") {
					t.Errorf("text line %q lacks key=value pairs", line)
				}
			},
		},
		{
			name: "json", format: logFormatJSON, level: "INFO",
			check: func(t *testing.T, line string) {
				t.Helper()

				var entry map[string]any
				if err := json.Unmarshal([]byte(line), &entry); err != nil {
					t.Fatalf("json line %q: %v", line, err)
				}

				if entry["level"] != "INFO" || entry["map_id"] != "m1" || entry["msg"] != "hello" {
					t.Errorf("json entry = %v", entry)
				}
			},
		},
		{name: "debug level keeps debug", format: logFormatText, level: "debug", wantDebug: true},
		{name: "unknown format", format: "xml", level: "info", wantErr: true},
		{name: "unknown level", format: logFormatText, level: "loud", wantErr: true},
		{name: "empty format", format: "", level: "info", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			logger, err := newLogger(&buf, tt.format, tt.level)
			if tt.wantErr {
				if err == nil {
					t.Fatal("want an error")
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			logger.Debug("debug line")

			if gotDebug := strings.Contains(buf.String(), "debug line"); gotDebug != tt.wantDebug {
				t.Errorf("debug logged = %v, want %v", gotDebug, tt.wantDebug)
			}

			buf.Reset()
			logger.Info("hello", "map_id", "m1")

			if tt.check != nil {
				tt.check(t, strings.TrimSpace(buf.String()))
			}
		})
	}
}
