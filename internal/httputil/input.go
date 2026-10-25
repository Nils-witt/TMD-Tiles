package httputil

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// MaxJSONBodySize caps a JSON request body read by DecodeJSON. Bodies are
// decoded in memory, so without a cap one request, even an unauthenticated one
// such as POST /refresh, could exhaust the server's memory. Handlers taking
// larger bodies, such as GeoJSON layers, set their own limit.
const MaxJSONBodySize = 1 << 20 // 1 MiB

// DecodeJSON answers 400 and returns false if r's body doesn't decode into v,
// or 413 if it exceeds MaxJSONBodySize.
func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxJSONBodySize)).Decode(v); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return false
		}

		http.Error(w, "invalid request body", http.StatusBadRequest)

		return false
	}

	return true
}

// PathUUID parses the {name} path value, answering 400 about label (e.g. "map
// id") if it isn't a UUID.
func PathUUID(w http.ResponseWriter, r *http.Request, name, label string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		http.Error(w, "invalid "+label, http.StatusBadRequest)
		return uuid.UUID{}, false
	}

	return id, true
}
