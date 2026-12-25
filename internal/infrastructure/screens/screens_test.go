package screens_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"nilswitt.dev/tmd-kit/screentoken"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/screens"
)

var errStoreDown = errors.New("database down")

type failingAccounts struct{}

func (failingAccounts) FindEnabledUserByOIDCSubject(context.Context, string) (string, error) {
	return "", errStoreDown
}

// TestFailuresAreNoRejection keeps a check that failed apart from a token
// that is not accepted: a screen tries again after the one.
func TestFailuresAreNoRejection(t *testing.T) {
	t.Parallel()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	issuer, err := screentoken.NewIssuer(key)
	if err != nil {
		t.Fatal(err)
	}

	raw, _, err := issuer.Issue(screentoken.Grant{Screen: "s", User: "u", Maps: []string{"019a0000-0000-7000-8000-000000000001"}})
	if err != nil {
		t.Fatal(err)
	}

	keyHandler, err := screentoken.KeyHandler(key)
	if err != nil {
		t.Fatal(err)
	}

	for name, h := range map[string]http.Handler{"no key": http.NotFoundHandler(), "no database": keyHandler} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(h)
			t.Cleanup(srv.Close)

			a, err := screens.New(srv.URL, failingAccounts{})
			if err != nil {
				t.Fatal(err)
			}

			if _, _, err := a.AuthenticateScreenToken(t.Context(), raw); err == nil || errors.Is(err, domain.ErrScreenTokenRejected) {
				t.Errorf("error = %v, want one that is no rejection", err)
			}
		})
	}
}

func TestIsScreenToken(t *testing.T) {
	t.Parallel()

	a, err := screens.New("https://api.example.com", failingAccounts{})
	if err != nil {
		t.Fatal(err)
	}

	encode := base64.RawURLEncoding.EncodeToString
	otherJWT := encode([]byte(`{"alg":"none"}`)) + "." + encode([]byte(`{"iss":"other"}`)) + "."

	for _, raw := range []string{"", "x", "tmd_tiles_api_x", otherJWT} {
		if a.IsScreenToken(raw) {
			t.Errorf("took %q for a screen token", raw)
		}
	}
}
