package handler

import (
	"net/http"

	"nilswitt.dev/tmd-tiles/internal/delivery/http/httputil"
)

// UIConfig is what the web UI needs before anyone has signed in: the public
// OpenID Connect client it signs in with (authorization code flow with
// PKCE). The access tokens it gets are this server's bearer tokens, so the
// provider must put the accepted audience (OIDC_AUDIENCE) in them.
type UIConfig struct {
	OIDC UIOIDCConfig `json:"oidc"`
}

// UIOIDCConfig names the provider and the client.
type UIOIDCConfig struct {
	Issuer   string `json:"issuer"`
	ClientID string `json:"clientId"`
	// Scope is space-separated.
	Scope string `json:"scope"`
}

// UIConfigHandler serves GET /ui-config, unauthenticated, since the UI needs
// it to sign in.
func UIConfigHandler(cfg UIConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !httputil.RequireMethod(w, r, http.MethodGet) {
			return
		}

		httputil.WriteJSON(w, http.StatusOK, cfg)
	}
}
