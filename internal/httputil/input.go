package httputil

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

// DecodeJSON answers 400 and returns false if r's body doesn't decode into v.
func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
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
