package handler

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/addresssync"
)

const (
	defaultAddressReverseLimit = 5
	maxAddressReverseLimit     = 20
)

// AddressReverseGeocoder finds the addresses nearest to a point on the
// address server; *addresssync.Client implements it.
type AddressReverseGeocoder interface {
	ReverseGeocode(ctx context.Context, latitude, longitude float64, limit int) ([]addresssync.NearbyAddress, error)
}

// AddressReverseHandler serves GET /address-reverse?lat=&lon=&limit=, proxying
// the address server's reverse lookup so its token never reaches the browser.
// A nil geocoder answers 503, since no address server is configured.
func AddressReverseHandler(geocoder AddressReverseGeocoder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if geocoder == nil {
			http.Error(w, "no address server is configured", http.StatusServiceUnavailable)
			return
		}

		query := r.URL.Query()

		latitude, err := coordinateParam(query, "lat", 90)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		longitude, err := coordinateParam(query, "lon", 180)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		limit := defaultAddressReverseLimit

		if raw := query.Get("limit"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > maxAddressReverseLimit {
				http.Error(w, "limit must be between 1 and 20", http.StatusBadRequest)
				return
			}

			limit = parsed
		}

		addresses, err := geocoder.ReverseGeocode(r.Context(), latitude, longitude, limit)
		if err != nil {
			slog.Error("address reverse lookup failed", "error", err)
			http.Error(w, "address server unavailable", http.StatusBadGateway)

			return
		}

		httputil.WriteJSON(w, http.StatusOK, addresses)
	}
}

// coordinateParam parses the required query parameter name as a finite
// number between -bound and bound.
func coordinateParam(query url.Values, name string, bound float64) (float64, error) {
	raw := query.Get(name)
	if raw == "" {
		return 0, fmt.Errorf("%s is required", name)
	}

	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || value < -bound || value > bound {
		return 0, fmt.Errorf("%s must be a number between %g and %g", name, -bound, bound)
	}

	return value, nil
}
