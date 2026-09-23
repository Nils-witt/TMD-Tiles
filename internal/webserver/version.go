package webserver

import (
	"net/http"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/version"
)

type versionResponse struct {
	Commit  string `json:"commit"`
	Version string `json:"version,omitempty"`
	// InstanceName is the operator-configured name of this instance, if any.
	InstanceName string `json:"instanceName,omitempty"`
	// ServerUUID is this instance's own persistent identifier (see
	// internal/serverid), stable across restarts.
	ServerUUID uuid.UUID `json:"serverUuid"`
}

// VersionHandler returns build metadata (git commit, and tag/version if the
// build was made from a tagged release) as JSON. Public, unauthenticated —
// the UI fetches it without a token. instanceName is the optional
// operator-configured name of this instance; serverUUID is this instance's
// persistent identifier from internal/serverid.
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
