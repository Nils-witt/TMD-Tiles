package webserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"nilswitt.dev/tileserve-go/internal/version"
)

const testCommit = "abc1234"

var testServerUUID = uuid.New()

//nolint:paralleltest // subtests mutate the shared package-level version.Version/version.Commit and must run sequentially
func TestVersionHandler(t *testing.T) {
	origVersion, origCommit := version.Version, version.Commit

	t.Cleanup(func() { version.Version, version.Commit = origVersion, origCommit })

	t.Run("untagged build omits version", func(t *testing.T) {
		version.Version = ""
		version.Commit = testCommit

		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
		w := httptest.NewRecorder()
		VersionHandler("", testServerUUID, nil).ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}

		var body versionResponse
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		if body.Commit != testCommit || body.Version != "" {
			t.Fatalf("body = %+v, want commit=abc1234 version=\"\"", body)
		}
	})

	t.Run("tagged build includes version", func(t *testing.T) {
		version.Version = "v1.2.3"
		version.Commit = testCommit

		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
		w := httptest.NewRecorder()
		VersionHandler("", testServerUUID, nil).ServeHTTP(w, r)

		var body versionResponse
		if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		if body.Commit != testCommit || body.Version != "v1.2.3" {
			t.Fatalf("body = %+v, want commit=abc1234 version=v1.2.3", body)
		}
	})
}

// TestVersionHandlerFields covers the fields that don't depend on the mutable
// version package variables.
func TestVersionHandlerFields(t *testing.T) {
	t.Parallel()

	t.Run("includes instance name when set", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/version", nil)
		w := httptest.NewRecorder()
		VersionHandler("Staging", testServerUUID, nil).ServeHTTP(w, r)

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
		VersionHandler("", testServerUUID, nil).ServeHTTP(w, r)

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
		VersionHandler("", testServerUUID, nil).ServeHTTP(w, r)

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
		VersionHandler("", testServerUUID, func() bool { return true }).ServeHTTP(w, r)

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
		VersionHandler("", testServerUUID, nil).ServeHTTP(w, r)

		if w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
		}
	})
}
