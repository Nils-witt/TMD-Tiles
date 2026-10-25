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
			// Every remote authenticates as this server's own UUID, so no
			// per-remote key id is needed.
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
