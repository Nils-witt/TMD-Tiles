package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUIConfigHandler(t *testing.T) {
	t.Parallel()

	cfg := UIConfig{OIDC: UIOIDCConfig{Issuer: "https://idp.example.com/application/o/tiles/", ClientID: "tiles-ui", Scope: "openid profile"}}

	tests := []struct {
		name       string
		method     string
		wantStatus int
	}{
		{name: "get", method: http.MethodGet, wantStatus: http.StatusOK},
		{name: "post", method: http.MethodPost, wantStatus: http.StatusMethodNotAllowed},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := httptest.NewRecorder()
			UIConfigHandler(cfg).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), tc.method, "/ui-config", nil))

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}

			if tc.wantStatus != http.StatusOK {
				return
			}

			var got map[string]map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}

			if got["oidc"]["clientId"] != "tiles-ui" || got["oidc"]["issuer"] != cfg.OIDC.Issuer || got["oidc"]["scope"] != "openid profile" {
				t.Fatalf("body = %v", got)
			}
		})
	}
}
