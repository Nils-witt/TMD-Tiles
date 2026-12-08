package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"nilswitt.dev/tmd-kit/logout"
)

// fakeLogoutReceiver stands in for logout.Service, which verifies the token
// itself (tmd-kit's tests cover the token rules).
type fakeLogoutReceiver struct {
	called bool
	token  string
	err    error
}

func (f *fakeLogoutReceiver) BackchannelLogout(_ context.Context, rawToken string) error {
	f.called = true
	f.token = rawToken

	return f.err
}

func postLogout(t *testing.T, receiver LogoutReceiver, rawToken string) *httptest.ResponseRecorder {
	t.Helper()

	form := url.Values{}
	if rawToken != "" {
		form.Set("logout_token", rawToken)
	}

	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/login/oidc/backchannel-logout", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	w := httptest.NewRecorder()
	BackchannelLogoutHandler(receiver).ServeHTTP(w, r)

	return w
}

func TestBackchannelLogoutHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		token        string
		receiverErr  error
		wantStatus   int
		wantError    string
		wantReceived bool
	}{
		{name: "accepted", token: "token", wantStatus: http.StatusOK, wantReceived: true},
		{name: "missing logout token", wantStatus: http.StatusBadRequest, wantError: "invalid_request"},
		{
			name: "rejected token", token: "token", receiverErr: fmt.Errorf("%w: bad signature", logout.ErrInvalid),
			wantStatus: http.StatusBadRequest, wantError: "invalid_request", wantReceived: true,
		},
		{
			name: "failure to apply", token: "token", receiverErr: errors.New("database unavailable"),
			wantStatus: http.StatusBadRequest, wantError: "server_error", wantReceived: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			receiver := &fakeLogoutReceiver{err: tc.receiverErr}
			w := postLogout(t, receiver, tc.token)

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}

			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}

			if receiver.called != tc.wantReceived || (tc.wantReceived && receiver.token != tc.token) {
				t.Fatalf("received = %v (%q), want %v", receiver.called, receiver.token, tc.wantReceived)
			}

			if tc.wantError != "" {
				assertLogoutError(t, w, tc.wantError)
			}
		})
	}
}

func TestBackchannelLogoutHandlerRejectsGet(t *testing.T) {
	t.Parallel()

	receiver := &fakeLogoutReceiver{}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/login/oidc/backchannel-logout", nil)
	w := httptest.NewRecorder()

	BackchannelLogoutHandler(receiver).ServeHTTP(w, r)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}

	if receiver.called {
		t.Fatal("a GET request reached the logout receiver")
	}
}

func assertLogoutError(t *testing.T, w *httptest.ResponseRecorder, wantCode string) {
	t.Helper()

	var body struct {
		Error string `json:"error"`
	}

	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", w.Body.String(), err)
	}

	if body.Error != wantCode {
		t.Fatalf("error = %q, want %q", body.Error, wantCode)
	}
}
