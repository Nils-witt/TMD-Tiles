// Package httputil provides shared HTTP request and response helpers.
package httputil

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// RequireMethod answers 405 unless r uses method, returning whether to
// continue.
func RequireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}

	return true
}

// QueryBoolParam returns (nil, true) for a missing parameter.
func QueryBoolParam(w http.ResponseWriter, r *http.Request, name string) (value *bool, ok bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, true
	}

	b, err := strconv.ParseBool(raw)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid %s: must be true or false", name), http.StatusBadRequest)
		return nil, false
	}

	return &b, true
}

// QueryFloatParam returns (nil, true) for a missing parameter.
func QueryFloatParam(w http.ResponseWriter, r *http.Request, name string) (value *float64, ok bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, true
	}

	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid %s: must be a number", name), http.StatusBadRequest)
		return nil, false
	}

	return &f, true
}

// QueryTimeParam parses an RFC 3339 timestamp, returning (nil, true) for a
// missing parameter.
func QueryTimeParam(w http.ResponseWriter, r *http.Request, name string) (value *time.Time, ok bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, true
	}

	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		http.Error(w, "invalid "+name+": must be an RFC 3339 timestamp", http.StatusBadRequest)
		return nil, false
	}

	return &t, true
}

// QueryIntParam parses a non-negative int, returning (0, true) for a missing
// parameter.
func QueryIntParam(w http.ResponseWriter, r *http.Request, name string) (value int, ok bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, true
	}

	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		http.Error(w, "invalid "+name+": must be a non-negative integer", http.StatusBadRequest)
		return 0, false
	}

	return n, true
}
