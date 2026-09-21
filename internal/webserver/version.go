package webserver

import (
	"net/http"

	"nilswitt.dev/tileserve-go/internal/httputil"
	"nilswitt.dev/tileserve-go/internal/version"
)

type versionResponse struct {
	Commit  string `json:"commit"`
	Version string `json:"version,omitempty"`
	// InstanceName is the operator-configured name of this instance, if any.
	InstanceName string `json:"instanceName,omitempty"`
}

// VersionHandler returns build metadata (git commit, and tag/version if the
// build was made from a tagged release) as JSON. Public, unauthenticated —
// the UI fetches it without a token. instanceName is the optional
// operator-configured name of this instance.
func VersionHandler(instanceName string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		httputil.WriteJSON(w, http.StatusOK, versionResponse{
			Commit:       version.Commit,
			Version:      version.Version,
			InstanceName: instanceName,
		})
	}
}
