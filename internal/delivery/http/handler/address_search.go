package handler

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/addresssync"
)

const (
	defaultAddressSearchLimit = 10
	maxAddressSearchLimit     = 50
	minAddressSearchLength    = 2
	maxAddressSearchLength    = 200
)

// AddressSearcher searches the address server; *addresssync.Client
// implements it.
type AddressSearcher interface {
	SearchAddresses(ctx context.Context, q string, limit int) ([]addresssync.Address, error)
}

// AddressSearchHandler serves GET /address-search?q=&limit=, proxying the
// address server's search so its token never reaches the browser. A nil
// searcher answers 503, since no address server is configured.
func AddressSearchHandler(searcher AddressSearcher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if searcher == nil {
			http.Error(w, "no address server is configured", http.StatusServiceUnavailable)
			return
		}

		query := r.URL.Query()

		q := strings.TrimSpace(query.Get("q"))
		if n := utf8.RuneCountInString(q); n < minAddressSearchLength || n > maxAddressSearchLength {
			http.Error(w, "q must be 2 to 200 characters long", http.StatusBadRequest)
			return
		}

		limit := defaultAddressSearchLimit

		if raw := query.Get("limit"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > maxAddressSearchLimit {
				http.Error(w, "limit must be between 1 and 50", http.StatusBadRequest)
				return
			}

			limit = parsed
		}

		addresses, err := searcher.SearchAddresses(r.Context(), q, limit)
		if addresssync.IsStatus(err, http.StatusBadRequest) {
			// The address server needs 2 characters of the street itself.
			httputil.WriteJSON(w, http.StatusOK, []addresssync.Address{})
			return
		}

		if err != nil {
			slog.Error("address search failed", "error", err)
			http.Error(w, "address server unavailable", http.StatusBadGateway)

			return
		}

		httputil.WriteJSON(w, http.StatusOK, addresses)
	}
}
