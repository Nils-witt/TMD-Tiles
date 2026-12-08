package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/addresssync"
)

type fakeAddressSearcher struct {
	addresses []addresssync.Address
	err       error
}

func (f fakeAddressSearcher) SearchAddresses(context.Context, string, int) ([]addresssync.Address, error) {
	return f.addresses, f.err
}

func TestAddressSearchHandler(t *testing.T) {
	t.Parallel()

	found := fakeAddressSearcher{addresses: []addresssync.Address{{Street: "Hauptstraße"}}}

	tests := []struct {
		name     string
		searcher AddressSearcher
		target   string
		want     int
	}{
		{name: "not configured", target: "/address-search?q=Haupt", want: http.StatusServiceUnavailable},
		{name: "found", searcher: found, target: "/address-search?q=Haupt", want: http.StatusOK},
		{name: "query too short", searcher: found, target: "/address-search?q=H", want: http.StatusBadRequest},
		{name: "limit out of range", searcher: found, target: "/address-search?q=Haupt&limit=51", want: http.StatusBadRequest},
		{name: "upstream rejects query", searcher: fakeAddressSearcher{err: &addresssync.StatusError{Status: http.StatusBadRequest}}, target: "/address-search?q=H%201", want: http.StatusOK},
		{name: "upstream down", searcher: fakeAddressSearcher{err: errors.New("connection refused")}, target: "/address-search?q=Haupt", want: http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil)
			w := httptest.NewRecorder()
			AddressSearchHandler(tt.searcher).ServeHTTP(w, r)

			if w.Code != tt.want {
				t.Errorf("status = %d, want %d (body %q)", w.Code, tt.want, w.Body.String())
			}
		})
	}
}
