package webserver

import (
	"net/http"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/version"
)

type versionResponse struct {
	Commit       string `json:"commit"`
	Version      string `json:"version,omitempty"`
	InstanceName string `json:"instanceName,omitempty"`
	// ServerUUID is stable across restarts (see internal/serverid).
	ServerUUID uuid.UUID `json:"serverUuid"`
}

// VersionHandler serves the build metadata and instance identity,
// unauthenticated, since the UI fetches it without a token.
func VersionHandler(instanceName string, serverUUID uuid.UUID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, versionResponse{
			Commit:       version.Commit,
			Version:      version.Version,
			InstanceName: instanceName,
			ServerUUID:   serverUUID,
		})
	}
}
