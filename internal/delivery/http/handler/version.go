package handler

import (
	"net/http"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/buildinfo"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
)

type versionResponse struct {
	Commit string `json:"commit"`
	// Version is the release tag, or "dev" for an untagged build.
	Version      string `json:"version"`
	InstanceName string `json:"instanceName,omitempty"`
	// ServerUUID is stable across restarts (see internal/serverid).
	ServerUUID uuid.UUID `json:"serverUuid"`
	// AddressServerAvailable tells the UI to offer address autocompletion
	// and the per-map address sync switch.
	AddressServerAvailable bool `json:"addressServerAvailable"`
}

// VersionHandler serves the build metadata and instance identity,
// unauthenticated, since the UI fetches it without a token.
// addressServerAvailable is asked on every request, as service discovery may
// find the address server after startup; nil means never.
func VersionHandler(
	build buildinfo.Info,
	instanceName string,
	serverUUID uuid.UUID,
	addressServerAvailable func() bool,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, versionResponse{
			Commit:       build.Commit,
			Version:      build.Version,
			InstanceName: instanceName,
			ServerUUID:   serverUUID,

			AddressServerAvailable: addressServerAvailable != nil && addressServerAvailable(),
		})
	}
}
