package webserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/buildinfo"
)

const testCommit = "abc1234"

var testServerUUID = uuid.New()

func TestVersionHandler(t *testing.T) {
	t.Parallel()

	build := buildinfo.Info{Version: "v1.2.3", Commit: testCommit}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
	w := httptest.NewRecorder()
	VersionHandler(build, "", testServerUUID, nil).ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var body versionResponse
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if body.Commit != testCommit || body.Version != "v1.2.3" {
		t.Fatalf("body = %+v, want commit=abc1234 version=v1.2.3", body)
	}
}

// TestVersionHandlerFields covers the instance fields.
func TestVersionHandlerFields(t *testing.T) {
	t.Parallel()

	t.Run("includes instance name when set", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
		w := httptest.NewRecorder()
		VersionHandler(buildinfo.Info{}, "Staging", testServerUUID, nil).ServeHTTP(w, r)

		var body versionResponse
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		if body.InstanceName != "Staging" {
			t.Fatalf("body = %+v, want instanceName=Staging", body)
		}
	})

	t.Run("omits instance name when empty", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
		w := httptest.NewRecorder()
		VersionHandler(buildinfo.Info{}, "", testServerUUID, nil).ServeHTTP(w, r)

		var raw map[string]any
		if err := json.NewDecoder(w.Body).Decode(&raw); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		if _, ok := raw["instanceName"]; ok {
			t.Fatalf("body = %v, want no instanceName key", raw)
		}
	})

	t.Run("includes server uuid", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
		w := httptest.NewRecorder()
		VersionHandler(buildinfo.Info{}, "", testServerUUID, nil).ServeHTTP(w, r)

		var body versionResponse
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		if body.ServerUUID != testServerUUID {
			t.Fatalf("body.ServerUUID = %s, want %s", body.ServerUUID, testServerUUID)
		}
	})

	t.Run("reports address server availability", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
		w := httptest.NewRecorder()
		VersionHandler(buildinfo.Info{}, "", testServerUUID, func() bool { return true }).ServeHTTP(w, r)

		var body versionResponse
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		if !body.AddressServerAvailable {
			t.Fatalf("body = %+v, want addressServerAvailable", body)
		}
	})

	t.Run("rejects non-GET methods", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/version", nil)
		w := httptest.NewRecorder()
		VersionHandler(buildinfo.Info{}, "", testServerUUID, nil).ServeHTTP(w, r)

		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
		}
	})
}
