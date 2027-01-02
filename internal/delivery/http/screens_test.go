package http

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/screentoken"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/screens"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

// TestScreenToken checks what a screen reaches on the real route table: the
// maps it was sent, as far as the user who sent them sees them.
func TestScreenToken(t *testing.T) {
	t.Parallel()

	env := newTokenEnv(t)

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	issuer, err := screentoken.NewIssuer(key)
	if err != nil {
		t.Fatal(err)
	}

	keyHandler, err := screentoken.KeyHandler(key)
	if err != nil {
		t.Fatal(err)
	}

	api := httptest.NewServer(keyHandler)
	t.Cleanup(api.Close)

	screenAuth, err := screens.New(api.URL+"/", env.st)
	if err != nil {
		t.Fatal(err)
	}

	dataRoot := t.TempDir()
	h := New(Deps{
		Store: env.st, Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(), Tokens: env.services,
		DataRoot: dataRoot, Screens: screenAuth,
	})

	createMap := func(owner string) string {
		t.Helper()

		m, err := env.st.CreateMap(t.Context(), domain.NewMap{Name: "screen-" + uuid.NewString()[:8], CreatedBy: owner, CurrentVersion: "1"})
		if err != nil {
			t.Fatalf("CreateMap: %v", err)
		}

		dir := filepath.Join(tilearchive.MapVersionDir(dataRoot, m.UUID, "1"), "0", "0")
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, "0.png"), []byte("tile"), 0o600); err != nil {
			t.Fatal(err)
		}

		return m.UUID.String()
	}

	token := func(user string, maps ...string) string {
		t.Helper()

		raw, _, err := issuer.Issue(screentoken.Grant{Screen: uuid.NewString(), User: user, Maps: maps})
		if err != nil {
			t.Fatal(err)
		}

		return raw
	}

	do := func(method, path, raw string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader("{}"))
		if raw != "" {
			r.Header.Set("Authorization", "Bearer "+raw)
		}

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w
	}

	sent, other, foreign := createMap(env.user.username), createMap(env.user.username), createMap(env.admin.username)
	screen := token(env.user.subject, sent, foreign)
	at := func(id, rest string) string { return mapsPath + "/" + id + rest }

	const tile = "/version/1/0/0/0.png"

	for _, tt := range []struct {
		name, method, path, token string
		want                      int
	}{
		{"sent map", http.MethodGet, at(sent, tile), screen, http.StatusOK},
		{"sent map, current version", http.MethodGet, at(sent, "/version/current/0/0/0.png"), screen, http.StatusOK},
		{"layers of it", http.MethodGet, at(sent, "/version/1/layers"), screen, http.StatusOK},
		{"geo objects of it", http.MethodGet, at(sent, "/version/1/geo-objects"), screen, http.StatusOK},
		{"map of the sender that was not sent", http.MethodGet, at(other, tile), screen, http.StatusForbidden},
		{"map the sender may not see", http.MethodGet, at(foreign, tile), screen, http.StatusForbidden},
		{"admin's sent map", http.MethodGet, at(foreign, tile), token(env.admin.subject, foreign), http.StatusOK},

		{"details of the map", http.MethodGet, at(sent, ""), screen, http.StatusForbidden},
		{"who may see it", http.MethodGet, at(sent, "/permissions"), screen, http.StatusForbidden},
		{"archive", http.MethodGet, at(sent, "/version/1/archive"), screen, http.StatusForbidden},
		{"admin routes", http.MethodGet, usersPath, token(env.admin.subject, sent), http.StatusForbidden},
		{"own account", http.MethodGet, "/permissions/me", screen, http.StatusForbidden},
		{"tokens", http.MethodGet, apiTokensPath, screen, http.StatusForbidden},
		{"deleting the map", http.MethodDelete, at(sent, ""), screen, http.StatusForbidden},
		{"writing a layer", http.MethodPut, at(sent, "/version/1/layers/x"), screen, http.StatusForbidden},
		{"creating a map", http.MethodPost, mapsPath, token(env.admin.subject, sent), http.StatusForbidden},

		{"unknown sender", http.MethodGet, at(sent, tile), token("sub-"+uuid.NewString(), sent), http.StatusUnauthorized},
		{"map that is no uuid", http.MethodGet, at(sent, tile), token(env.user.subject, "x"), http.StatusUnauthorized},
		{"forged", http.MethodGet, at(sent, tile), screen[:len(screen)-6] + "AAAAAA", http.StatusUnauthorized},
		{"in the url", http.MethodGet, at(sent, tile) + "?token=" + screen, "", http.StatusUnauthorized},
		{"events", http.MethodGet, "/ws", screen, http.StatusUnauthorized},
		{"mcp", http.MethodPost, mcpPath, screen, http.StatusUnauthorized},
	} {
		if w := do(tt.method, tt.path, tt.token); w.Code != tt.want {
			t.Errorf("%s: %s %s = %d (%s), want %d", tt.name, tt.method, tt.path, w.Code, w.Body, tt.want)
		}
	}

	if body := do(http.MethodGet, mapsPath, screen).Body.String(); !strings.Contains(body, sent) || strings.Contains(body, other) || strings.Contains(body, foreign) {
		t.Errorf("GET /maps lists %s, want only %s", body, sent)
	}

	if err := env.st.DisableUser(t.Context(), env.user.subject, time.Now()); err != nil {
		t.Fatal(err)
	}

	if w := do(http.MethodGet, at(sent, tile), screen); w.Code != http.StatusUnauthorized {
		t.Errorf("after the sender was disabled: %d, want 401", w.Code)
	}

	api.Close()
	// The key is known by now, so the tile server needs the API no more.
	if w := do(http.MethodGet, at(foreign, tile), token(env.admin.subject, foreign)); w.Code != http.StatusOK {
		t.Errorf("while the api is away: %d, want 200", w.Code)
	}
}
