package webserver

import (
	"net/http/httptest"
	"testing"
)

func TestValidateSyncRemoteRequest(t *testing.T) {
	t.Parallel()

	const (
		testName    = "remote"
		testBaseURL = "https://example.com"
	)

	tests := []struct {
		name string
		req  syncRemoteRequest
		want bool
	}{
		{
			name: "valid",
			req:  syncRemoteRequest{Name: testName, BaseURL: testBaseURL, PollIntervalSec: 300},
			want: true,
		},
		{
			name: "missing name",
			req:  syncRemoteRequest{BaseURL: testBaseURL, PollIntervalSec: 300},
			want: false,
		},
		{
			name: "missing baseUrl",
			req:  syncRemoteRequest{Name: testName, PollIntervalSec: 300},
			want: false,
		},
		{
			name: "non-positive pollIntervalSec",
			req:  syncRemoteRequest{Name: testName, BaseURL: testBaseURL, PollIntervalSec: 0},
			want: false,
		},
		{
			// No remoteApiKeyId field exists any more: every sync remote
			// authenticates as this server's own persistent serverUuid (see
			// internal/sync), not a per-remote configured id, so a request
			// naming only name/baseUrl/pollIntervalSec is already complete.
			name: "no remote api key id required",
			req:  syncRemoteRequest{Name: testName, BaseURL: testBaseURL, PollIntervalSec: 60},
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := httptest.NewRecorder()
			if got := validateSyncRemoteRequest(w, tc.req); got != tc.want {
				t.Errorf("validateSyncRemoteRequest(%+v) = %v, want %v", tc.req, got, tc.want)
			}
		})
	}
}
