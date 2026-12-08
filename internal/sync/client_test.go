package sync

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"nilswitt.dev/tmd-tiles/internal/infrastructure/postgres"
)

func testKeyPair(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	return key
}

// testRemoteUUID is the server UUID the fake remotes report on /version and
// require as the aud of API-key JWTs.
var testRemoteUUID = uuid.MustParse("019a0000-0000-7000-8000-0000000000bb")

// newRemoteMux serves /version like a remote, which Client asks for the
// audience of its tokens.
func newRemoteMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"serverUuid": testRemoteUUID.String()})
	})

	return mux
}

// requireAPIKeyJWT mimics the remote's auth gate closely enough to exercise
// Client's request building.
func requireAPIKeyJWT(t *testing.T, wantKeyID uuid.UUID, wantKey *rsa.PrivateKey, handler http.HandlerFunc) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		tokenString, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		claims := &jwt.RegisteredClaims{}

		token, err := jwt.ParseWithClaims(tokenString, claims, func(tok *jwt.Token) (any, error) {
			kid, _ := tok.Header["kid"].(string)
			if kid != wantKeyID.String() {
				return nil, jwt.ErrTokenSignatureInvalid
			}

			if tok.Method != jwt.SigningMethodRS256 {
				return nil, jwt.ErrTokenSignatureInvalid
			}

			return &wantKey.PublicKey, nil
		}, jwt.WithExpirationRequired(), jwt.WithAudience(testRemoteUUID.String()))
		if err != nil || !token.Valid {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		handler(w, r)
	}
}

func TestClientListMaps(t *testing.T) {
	t.Parallel()

	mapID := uuid.New()
	want := []postgres.MapRecord{{UUID: mapID, Name: "test-map", Description: "a test map", CurrentVersion: "3"}}

	key := testKeyPair(t)
	keyID := uuid.New()

	mux := newRemoteMux()
	mux.HandleFunc("/maps", requireAPIKeyJWT(t, keyID, key, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method %s", r.Method)
		}

		_ = json.NewEncoder(w).Encode(want)
	}))

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(srv.URL, keyID, key)

	got, err := client.ListMaps(t.Context())
	if err != nil {
		t.Fatalf("ListMaps: %v", err)
	}

	if len(got) != 1 || got[0].UUID != mapID || got[0].Description != "a test map" || got[0].CurrentVersion != "3" {
		t.Fatalf("ListMaps() = %+v, want %+v", got, want)
	}
}

func TestClientListMapsRejectsBadStatus(t *testing.T) {
	t.Parallel()

	key := testKeyPair(t)

	mux := newRemoteMux()
	mux.HandleFunc("/maps", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(srv.URL, uuid.New(), key)

	if _, err := client.ListMaps(t.Context()); err == nil {
		t.Fatal("ListMaps() with a rejected request should return an error")
	}
}

// TestClientAudience checks that /version is asked once, and that a remote
// naming no server UUID gets no request at all.
func TestClientAudience(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		versionBody     string
		wantErr         bool
		wantMapsCalls   int32
		wantVersionHits int32
	}{
		{name: "remote names its uuid", versionBody: `{"serverUuid":"` + testRemoteUUID.String() + `"}`, wantMapsCalls: 2, wantVersionHits: 1},
		{name: "remote names no uuid", versionBody: `{"commit":"abc"}`, wantErr: true, wantVersionHits: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			key := testKeyPair(t)
			keyID := uuid.New()

			var versionHits, mapsCalls atomic.Int32

			mux := http.NewServeMux()
			mux.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
				versionHits.Add(1)

				_, _ = w.Write([]byte(tt.versionBody))
			})
			mux.HandleFunc("/maps", requireAPIKeyJWT(t, keyID, key, func(w http.ResponseWriter, _ *http.Request) {
				mapsCalls.Add(1)

				_, _ = w.Write([]byte("[]"))
			}))

			srv := httptest.NewServer(mux)
			defer srv.Close()

			client := NewClient(srv.URL, keyID, key)

			for range 2 {
				if _, err := client.ListMaps(t.Context()); (err != nil) != tt.wantErr {
					t.Fatalf("ListMaps() error = %v, wantErr %v", err, tt.wantErr)
				}
			}

			if got := mapsCalls.Load(); got != tt.wantMapsCalls {
				t.Errorf("/maps answered %d requests, want %d", got, tt.wantMapsCalls)
			}

			if got := versionHits.Load(); got != tt.wantVersionHits {
				t.Errorf("/version asked %d times, want %d", got, tt.wantVersionHits)
			}
		})
	}
}

func TestClientDownloadArchive(t *testing.T) {
	t.Parallel()

	mapID := uuid.New()
	body := []byte("fake-zip-bytes")

	key := testKeyPair(t)
	keyID := uuid.New()

	mux := newRemoteMux()
	mux.HandleFunc("/maps/"+mapID.String()+"/version/3/archive", requireAPIKeyJWT(t, keyID, key, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := NewClient(srv.URL, keyID, key)

	tmpPath, err := client.DownloadArchive(t.Context(), mapID, "3")
	if err != nil {
		t.Fatalf("DownloadArchive: %v", err)
	}
	defer func() { _ = os.Remove(tmpPath) }()

	got, err := os.ReadFile(tmpPath)
	if err != nil {
		t.Fatalf("read downloaded archive: %v", err)
	}

	if string(got) != string(body) {
		t.Fatalf("downloaded archive = %q, want %q", got, body)
	}
}
