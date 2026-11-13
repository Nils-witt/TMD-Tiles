package webserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"nilswitt.dev/tileserve-go/internal/addresssync"
)

type fakeAddressReverseGeocoder struct {
	addresses []addresssync.NearbyAddress
	err       error
}

func (f fakeAddressReverseGeocoder) ReverseGeocode(context.Context, float64, float64, int) ([]addresssync.NearbyAddress, error) {
	return f.addresses, f.err
}

func TestAddressReverseHandler(t *testing.T) {
	t.Parallel()

	found := fakeAddressReverseGeocoder{addresses: []addresssync.NearbyAddress{{Address: addresssync.Address{Street: "Hauptstraße"}}}}

	tests := []struct {
		name     string
		geocoder AddressReverseGeocoder
		target   string
		want     int
	}{
		{name: "not configured", target: "/address-reverse?lat=50.7&lon=7.1", want: http.StatusServiceUnavailable},
		{name: "found", geocoder: found, target: "/address-reverse?lat=50.7&lon=7.1", want: http.StatusOK},
		{name: "latitude missing", geocoder: found, target: "/address-reverse?lon=7.1", want: http.StatusBadRequest},
		{name: "latitude out of range", geocoder: found, target: "/address-reverse?lat=91&lon=7.1", want: http.StatusBadRequest},
		{name: "longitude not a number", geocoder: found, target: "/address-reverse?lat=50.7&lon=NaN", want: http.StatusBadRequest},
		{name: "limit out of range", geocoder: found, target: "/address-reverse?lat=50.7&lon=7.1&limit=21", want: http.StatusBadRequest},
		{name: "upstream down", geocoder: fakeAddressReverseGeocoder{err: errors.New("connection refused")}, target: "/address-reverse?lat=50.7&lon=7.1", want: http.StatusBadGateway},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil)
			w := httptest.NewRecorder()
			AddressReverseHandler(tt.geocoder).ServeHTTP(w, r)

			if w.Code != tt.want {
				t.Errorf("status = %d, want %d (body %q)", w.Code, tt.want, w.Body.String())
			}
		})
	}
}
