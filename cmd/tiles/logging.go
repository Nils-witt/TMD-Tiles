package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"

	"nilswitt.dev/tmd-kit/logging"
)

const (
	logFormatText = string(logging.FormatText)
	logFormatJSON = string(logging.FormatJSON)
)

// newLogger builds the handler every log line goes through (tmd-kit logging),
// in format (text or json), dropping lines below level (debug, info, warn or
// error).
func newLogger(w io.Writer, format, level string) (*slog.Logger, error) {
	var c logging.Config
	if err := c.Level.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("log-level: %w", err)
	}

	switch format {
	case logFormatText, logFormatJSON:
		c.Format = logging.Format(format)
	default:
		return nil, fmt.Errorf("log-format: %q is neither %q nor %q", format, logFormatText, logFormatJSON)
	}

	return logging.New(w, c), nil
}

func fatal(msg string, err error) {
	slog.Error(msg, "error", err)
	os.Exit(1)
}
