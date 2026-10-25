package oidc

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"nilswitt.dev/tileserve-go/internal/store"
)

const uiDefaultPath = "/ui/"

func TestSanitizeRedirectPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "empty defaults to ui", path: "", want: uiDefaultPath},
		{name: "valid absolute path", path: "/login", want: "/login"},
		{name: "valid nested path", path: "/ui/", want: uiDefaultPath},
		{name: "relative path rejected", path: "login", want: uiDefaultPath},
		{name: "protocol-relative rejected", path: "//evil.example.com", want: uiDefaultPath},
		{name: "absolute url rejected", path: "https://evil.example.com/", want: uiDefaultPath},
		{name: "backslash rejected", path: "/\\evil.example.com", want: uiDefaultPath},
		{name: "tab that browsers drop rejected", path: "/\t/evil.example.com", want: uiDefaultPath},
		{name: "newline rejected", path: "/\n/evil.example.com", want: uiDefaultPath},
		{name: "delete character rejected", path: "/\x7f/evil.example.com", want: uiDefaultPath},
		{name: "deep link with query kept", path: "/ui/maps/abc?version=2", want: "/ui/maps/abc?version=2"},
		{name: "percent-encoded tab stays a path", path: "/%09/evil.example.com", want: "/%09/evil.example.com"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := sanitizeRedirectPath(tc.path); got != tc.want {
				t.Errorf("sanitizeRedirectPath(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestFirstNonEmpty(t *testing.T) {
	t.Parallel()

	if got := FirstNonEmpty("", "", "c"); got != "c" {
		t.Errorf("FirstNonEmpty() = %q, want %q", got, "c")
	}

	if got := FirstNonEmpty("a", "b"); got != "a" {
		t.Errorf("FirstNonEmpty() = %q, want %q", got, "a")
	}

	if got := FirstNonEmpty("", ""); got != "" {
		t.Errorf("FirstNonEmpty() = %q, want empty string", got)
	}
}

func TestRandomOIDCValue(t *testing.T) {
	t.Parallel()

	a, err := randomOIDCValue()
	if err != nil {
		t.Fatalf("randomOIDCValue: %v", err)
	}

	if a == "" {
		t.Fatal("randomOIDCValue returned an empty value")
	}

	b, err := randomOIDCValue()
	if err != nil {
		t.Fatalf("randomOIDCValue: %v", err)
	}

	if a == b {
		t.Fatal("randomOIDCValue produced the same value twice")
	}
}

func testLoginAuthenticator() *Authenticator {
	return &Authenticator{oauth2Config: oauth2.Config{
		ClientID:    "tileserve",
		RedirectURL: "https://tiles.example.com/login/oidc/callback",
		Endpoint:    oauth2.Endpoint{AuthURL: "https://idp.example.com/auth"},
	}}
}

func TestLoginHandlerSendsPKCEChallenge(t *testing.T) {
	t.Parallel()

	w := httptest.NewRecorder()
	LoginHandler(testLoginAuthenticator()).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/login/oidc", nil))

	if w.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusFound)
	}

	location, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse Location: %v", err)
	}

	var verifier string

	for _, c := range w.Result().Cookies() {
		if c.Name == oidcVerifierCookie {
			verifier = c.Value

			if !c.HttpOnly {
				t.Error("PKCE verifier cookie isn't HttpOnly")
			}
		}
	}

	if verifier == "" {
		t.Fatal("no PKCE verifier cookie set")
	}

	sum := sha256.Sum256([]byte(verifier))
	q := location.Query()

	if got, want := q.Get("code_challenge"), base64.RawURLEncoding.EncodeToString(sum[:]); got != want {
		t.Errorf("code_challenge = %q, want the S256 of the verifier cookie %q", got, want)
	}

	if got := q.Get("code_challenge_method"); got != "S256" {
		t.Errorf("code_challenge_method = %q, want S256", got)
	}
}

// TestCallbackHandlerRejectsEarly covers the refusals before the code is
// exchanged, so no provider or store is needed.
func TestCallbackHandlerRejectsEarly(t *testing.T) {
	t.Parallel()

	const state = "the-state"

	tests := []struct {
		name       string
		query      string
		cookies    map[string]string
		wantStatus int
	}{
		{
			name:       "provider error is not echoed",
			query:      "error=" + url.QueryEscape("<b>pwned</b>"),
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "state without its pkce verifier",
			query:      "state=" + state + "&code=abc",
			cookies:    map[string]string{oidcStateCookie: state, oidcNonceCookie: "n"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "mismatched state",
			query:      "state=other&code=abc",
			cookies:    map[string]string{oidcStateCookie: state, oidcNonceCookie: "n", oidcVerifierCookie: "v"},
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/login/oidc/callback?"+tt.query, nil)
			for name, value := range tt.cookies {
				r.AddCookie(&http.Cookie{Name: name, Value: value, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			}

			w := httptest.NewRecorder()
			CallbackHandler(testLoginAuthenticator(), nil, nil, store.DefaultSessionLifetimes).ServeHTTP(w, r)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}

			if strings.Contains(w.Body.String(), "pwned") {
				t.Errorf("body %q echoes the provider's error", w.Body.String())
			}
		})
	}
}
