package http

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"nilswitt.dev/tmd-kit/oidcauth"

	"nilswitt.dev/tmd-tiles/internal/domain"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/tilearchive"
	"nilswitt.dev/tmd-tiles/internal/infrastructure/uploadparts"
	"nilswitt.dev/tmd-tiles/internal/usecase/events"
)

// testMaxUpload is far above testTileArchive's size.
const testMaxUpload = 1 << 20

// uploadEnv is a router with a data root, for the resumable upload.
type uploadEnv struct {
	tokenEnv

	dataRoot string
	mapID    uuid.UUID
}

func newUploadEnv(t *testing.T) uploadEnv {
	t.Helper()

	env := uploadEnv{tokenEnv: newTokenEnv(t), dataRoot: t.TempDir()}

	accessTokens := fakeAccessTokens{
		env.admin.login: {Username: env.admin.username, Principal: oidcauth.Principal{Subject: env.admin.subject, Groups: []string{testAdminGroup}}},
		env.user.login:  {Username: env.user.username, Principal: oidcauth.Principal{Subject: env.user.subject}},
	}

	env.handler = New(Deps{
		Store: env.st, AccessTokens: accessTokens, Hub: events.NewHub(), SPA: http.NotFoundHandler(), ServerUUID: uuid.New(),
		DataRoot: env.dataRoot, ArchivePerms: tilearchive.DefaultArchivePerms, MaxUploadBytes: testMaxUpload, AdminGroup: testAdminGroup,
	})

	m, err := env.st.CreateMap(t.Context(), domain.NewMap{Name: "upload-" + uuid.NewString()[:8], CreatedBy: env.admin.username})
	if err != nil {
		t.Fatalf("CreateMap: %v", err)
	}

	env.mapID = m.UUID

	return env
}

// send makes an admin request with body and extra headers.
func (e uploadEnv) send(t *testing.T, method, path string, body []byte, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+e.admin.login)

	for k, v := range header {
		r.Header.Set(k, v)
	}

	w := httptest.NewRecorder()
	e.handler.ServeHTTP(w, r)

	return w
}

// startUpload creates a session for archive and returns its path.
func (e uploadEnv) startUpload(t *testing.T, archive []byte, digest string) string {
	t.Helper()

	body := fmt.Sprintf(`{"size": %d, "sha256": %q}`, len(archive), digest)

	w := e.send(t, http.MethodPost, "/maps/"+e.mapID.String()+"/uploads", []byte(body), map[string]string{"Content-Type": "application/json"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create upload = %d %s", w.Code, w.Body)
	}

	if got := w.Header().Get("Upload-Offset"); got != "0" {
		t.Errorf("Upload-Offset = %q, want 0", got)
	}

	return w.Header().Get("Location")
}

func (e uploadEnv) patch(t *testing.T, path string, offset int, chunk []byte) *httptest.ResponseRecorder {
	t.Helper()

	return e.send(t, http.MethodPatch, path, chunk, map[string]string{"Upload-Offset": strconv.Itoa(offset)})
}

func testTileArchive(t *testing.T) ([]byte, string) {
	t.Helper()

	var buf bytes.Buffer

	zw := zip.NewWriter(&buf)

	for _, name := range []string{"3/1/2.png", "3/1/3.png", "4/2/4.png"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := io.WriteString(w, "tile "+name); err != nil {
			t.Fatal(err)
		}
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(buf.Bytes())

	return buf.Bytes(), hex.EncodeToString(sum[:])
}

// TestResumableUpload sends an archive in chunks, resends one as a client
// that lost its answer would, and checks that the version goes live only on
// completion, after which no upload data is left.
func TestResumableUpload(t *testing.T) {
	t.Parallel()

	env := newUploadEnv(t)
	archive, digest := testTileArchive(t)
	path := env.startUpload(t, archive, digest)
	half := len(archive) / 2

	if w := env.patch(t, path, 0, archive[:half]); w.Code != http.StatusNoContent || w.Header().Get("Upload-Offset") != strconv.Itoa(half) {
		t.Fatalf("first chunk = %d, Upload-Offset %q", w.Code, w.Header().Get("Upload-Offset"))
	}

	// The same chunk again: the server says where to go on.
	w := env.patch(t, path, 0, archive[:half])
	if w.Code != http.StatusConflict || w.Header().Get("Upload-Offset") != strconv.Itoa(half) {
		t.Fatalf("resent chunk = %d, Upload-Offset %q", w.Code, w.Header().Get("Upload-Offset"))
	}

	if w := env.send(t, http.MethodPost, path+"/complete", nil, nil); w.Code != http.StatusConflict {
		t.Fatalf("early complete = %d, want 409", w.Code)
	}

	if m, err := env.st.GetMap(t.Context(), env.mapID); err != nil || m.CurrentVersion != "" {
		t.Fatalf("map before completion = %q, %v; want no version", m.CurrentVersion, err)
	}

	if w := env.send(t, http.MethodHead, path, nil, nil); w.Code != http.StatusOK || w.Header().Get("Upload-Offset") != strconv.Itoa(half) {
		t.Fatalf("HEAD = %d, Upload-Offset %q", w.Code, w.Header().Get("Upload-Offset"))
	}

	if w := env.patch(t, path, half, archive[half:]); w.Code != http.StatusNoContent {
		t.Fatalf("second chunk = %d %s", w.Code, w.Body)
	}

	w = env.send(t, http.MethodPost, path+"/complete", nil, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("complete = %d %s", w.Code, w.Body)
	}

	var m domain.MapRecord
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil || m.CurrentVersion != "1" {
		t.Fatalf("completed map version = %q, %v; want 1", m.CurrentVersion, err)
	}

	if _, err := os.Stat(filepath.Join(tilearchive.MapDir(env.dataRoot, env.mapID), "1", "3", "1", "2.png")); err != nil {
		t.Errorf("tile of the new version: %v", err)
	}

	if w := env.send(t, http.MethodGet, path, nil, nil); w.Code != http.StatusNotFound {
		t.Errorf("session after completion = %d, want 404", w.Code)
	}

	parts, _ := os.ReadDir(tilearchive.UploadsDir(env.dataRoot))
	if len(parts) != 0 {
		t.Errorf("uploads dir holds %d files after completion, want 0", len(parts))
	}
}

func TestResumableUploadRejects(t *testing.T) {
	t.Parallel()

	env := newUploadEnv(t)
	archive, digest := testTileArchive(t)
	maps := "/maps/" + env.mapID.String() + "/uploads"
	jsonType := map[string]string{"Content-Type": "application/json"}

	tests := []struct {
		name string
		run  func(t *testing.T) *httptest.ResponseRecorder
		want int
	}{
		{name: "bad digest", want: http.StatusBadRequest, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			return env.send(t, http.MethodPost, maps, []byte(`{"size": 10, "sha256": "nope"}`), jsonType)
		}},
		{name: "too large", want: http.StatusBadRequest, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			return env.send(t, http.MethodPost, maps, fmt.Appendf(nil, `{"size": %d, "sha256": %q}`, testMaxUpload+1, digest), jsonType)
		}},
		{name: "largest allowed", want: http.StatusCreated, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			return env.send(t, http.MethodPost, maps, fmt.Appendf(nil, `{"size": %d, "sha256": %q}`, testMaxUpload, digest), jsonType)
		}},
		{name: "single request too large", want: http.StatusRequestEntityTooLarge, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			return env.send(t, http.MethodPost, "/maps/"+env.mapID.String()+"/upload", make([]byte, testMaxUpload+1), nil)
		}},
		{name: "missing offset", want: http.StatusBadRequest, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			return env.send(t, http.MethodPatch, env.startUpload(t, archive, digest), archive, nil)
		}},
		{name: "chunk past the end", want: http.StatusRequestEntityTooLarge, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			return env.patch(t, env.startUpload(t, archive, digest), 0, append(bytes.Clone(archive), 'x'))
		}},
		{name: "unknown session", want: http.StatusNotFound, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			return env.send(t, http.MethodGet, maps+"/"+uuid.NewString(), nil, nil)
		}},
		{name: "checksum mismatch", want: http.StatusUnprocessableEntity, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			path := env.startUpload(t, archive, digest)
			corrupt := bytes.Clone(archive)
			corrupt[0] ^= 0xff

			if w := env.patch(t, path, 0, corrupt); w.Code != http.StatusNoContent {
				t.Fatalf("chunk = %d", w.Code)
			}

			return env.send(t, http.MethodPost, path+"/complete", nil, nil)
		}},
		{name: "lost part file", want: http.StatusGone, run: func(t *testing.T) *httptest.ResponseRecorder {
			t.Helper()

			path := env.startUpload(t, archive, digest)

			if err := uploadparts.Remove(env.dataRoot, uuid.MustParse(filepath.Base(path))); err != nil {
				t.Fatal(err)
			}

			return env.patch(t, path, 0, archive)
		}},
	}

	// Sequential: the cases share the admin's limit of open sessions, and
	// each that creates one ends it, by its failure or by the DELETE below.
	for _, tt := range tests {
		w := tt.run(t)
		if w.Code != tt.want {
			t.Errorf("%s = %d %s, want %d", tt.name, w.Code, w.Body, tt.want)
		}

		cleanUpUploads(t, env)
	}
}

// cleanUpUploads deletes the admin's open sessions on the test map.
func cleanUpUploads(t *testing.T, env uploadEnv) {
	t.Helper()

	ids, err := env.st.UploadSessionIDs(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for id := range ids {
		_ = env.st.AbortUploadSession(t.Context(), env.mapID, id, env.admin.username)
	}
}

func TestResumableUploadOtherUser(t *testing.T) {
	t.Parallel()

	env := newUploadEnv(t)
	archive, digest := testTileArchive(t)
	path := env.startUpload(t, archive, digest)

	// The plain user may not upload to the map at all.
	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		if w := env.do(t, method, path, env.user.login, false, ""); w.Code != http.StatusForbidden && w.Code != http.StatusNotFound {
			t.Errorf("%s by another user = %d, want 403 or 404", method, w.Code)
		}
	}

	if w := env.send(t, http.MethodDelete, path, nil, nil); w.Code != http.StatusNoContent {
		t.Errorf("DELETE by its creator = %d, want 204", w.Code)
	}
}
