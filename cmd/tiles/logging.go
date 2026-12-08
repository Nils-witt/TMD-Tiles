package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
)

const (
	logFormatText = "text"
	logFormatJSON = "json"
)

// newLogger builds the handler every log line goes through, in format (text or
// json), dropping lines below level (debug, info, warn or error).
func newLogger(w io.Writer, format, level string) (*slog.Logger, error) {
	var minLevel slog.Level
	if err := minLevel.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("log-level: %w", err)
	}

	opts := &slog.HandlerOptions{Level: minLevel}

	switch format {
	case logFormatText:
		return slog.New(slog.NewTextHandler(w, opts)), nil
	case logFormatJSON:
		return slog.New(slog.NewJSONHandler(w, opts)), nil
	default:
		return nil, fmt.Errorf("log-format: %q is neither %q nor %q", format, logFormatText, logFormatJSON)
	}
}

func fatal(msg string, err error) {
	slog.Error(msg, "error", err)
	os.Exit(1)
}
