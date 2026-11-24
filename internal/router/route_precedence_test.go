package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	spaMatch  = "spa"
	tileMatch = "tile-file"
)

// hit answers with the name of the handler that matched and, for tile files,
// the path values the fallback set.
func hit(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Matched", name)
		w.Header().Set("X-Path-Values", r.PathValue("id")+"|"+r.PathValue("version")+"|"+r.PathValue("filepath"))
		_, _ = w.Write([]byte(name))
	}
}

// newPrecedenceEngine mirrors the shape of the real route table under
// "/maps/{id}/version/{version}" with stub handlers.
func newPrecedenceEngine() http.Handler {
	engine := newEngine()
	g := routeGroup{engine}

	g.any("/healthz", hit("healthz"))
	g.get("/maps", hit("maps-list"))
	g.post("/maps", hit("maps-create"))
	g.get("/maps/:id", hit("maps-get"))
	g.get("/maps/:id/versions", hit("versions"))
	g.get("/users/directory", hit("user-directory"))
	g.put("/users/:username", hit("user-update"))

	g.delete("/maps/:id/version/:version", hit("version-delete"))
	g.get("/maps/:id/version/:version/bounds", hit("bounds"))
	g.get("/maps/:id/version/:version/archive", hit("archive"))
	g.get("/maps/:id/version/:version/download", hit("download"))
	g.get("/maps/:id/version/:version/geo-objects", hit("geo-objects-list"))
	g.get("/maps/:id/version/:version/geo-objects/:objectId", hit("geo-objects-item"))
	g.put("/maps/:id/version/:version/layers/:name/color", hit("layer-color"))

	g.get("/maps/:id/version/:version", hit("tile-file-exact"))
	engine.NoRoute(tileOrSPA(hit(tileMatch), hit(spaMatch)))

	return engine
}

// TestRoutePrecedence locks in what the route table relies on: literal
// sub-resources of a version win over the tile-file fallback, a bare version
// is served without a redirect, every other unmatched path goes to the SPA
// with status 200, and a known path with the wrong method is a 405.
func TestRoutePrecedence(t *testing.T) {
	t.Parallel()

	handler := newPrecedenceEngine()

	tests := []struct {
		name           string
		method         string
		path           string
		wantStatus     int
		wantMatch      string
		wantPathValues string // empty means don't check
	}{
		{"bounds literal wins over the fallback", http.MethodGet, "/maps/abc/version/3/bounds", http.StatusOK, "bounds", ""},
		{"archive literal wins over the fallback", http.MethodGet, "/maps/abc/version/3/archive", http.StatusOK, "archive", ""},
		{"download literal wins over the fallback", http.MethodGet, "/maps/abc/version/3/download", http.StatusOK, "download", ""},
		{"geo-objects collection literal wins", http.MethodGet, "/maps/abc/version/3/geo-objects", http.StatusOK, "geo-objects-list", ""},
		{"geo-objects item literal wins", http.MethodGet, "/maps/abc/version/3/geo-objects/obj-1", http.StatusOK, "geo-objects-item", "abc|3|"},
		{"HEAD reaches a GET route", http.MethodHead, "/maps/abc/version/3/bounds", http.StatusOK, "bounds", ""},
		{"a tile file falls through to the tile handler", http.MethodGet, "/maps/abc/version/3/0/0/0.png", http.StatusOK, tileMatch, "abc|3|0/0/0.png"},
		{"a tile file path is unescaped", http.MethodGet, "/maps/abc/version/cur%20rent/a%2Fb.png", http.StatusOK, tileMatch, "abc|cur rent|a/b.png"},
		{"a non-GET tile file still reaches the tile handler", http.MethodDelete, "/maps/abc/version/3/0/0/0.png", http.StatusOK, tileMatch, ""},
		{"a trailing slash reaches the tile handler, not a redirect", http.MethodGet, "/maps/abc/version/3/", http.StatusOK, tileMatch, "abc|3|"},
		{"a bare version hits the exact route, not a redirect", http.MethodGet, "/maps/abc/version/3", http.StatusOK, "tile-file-exact", "abc|3|"},
		{"DELETE on a bare version deletes it", http.MethodDelete, "/maps/abc/version/3", http.StatusOK, "version-delete", ""},
		{"a wrong method on a known path is a 405", http.MethodPatch, "/maps/abc/version/3", http.StatusMethodNotAllowed, "", ""},
		{"root serves the SPA", http.MethodGet, "/", http.StatusOK, spaMatch, ""},
		{"login page serves the SPA", http.MethodGet, "/login", http.StatusOK, spaMatch, ""},
		{"a deep admin app link serves the SPA", http.MethodGet, "/ui/some/deep/link", http.StatusOK, spaMatch, ""},
		{"a version path without a version serves the SPA", http.MethodGet, "/maps/abc/version//x", http.StatusOK, spaMatch, ""},
		{"a specific API route wins over the SPA", http.MethodGet, "/maps", http.StatusOK, "maps-list", ""},
		{"a parameterized API route wins over the SPA", http.MethodGet, "/maps/abc", http.StatusOK, "maps-get", "abc||"},
		{"a different method on the same path hits its own route", http.MethodPost, "/maps", http.StatusOK, "maps-create", ""},
		{"versions is not mistaken for a version", http.MethodGet, "/maps/abc/versions", http.StatusOK, "versions", ""},
		{"a literal sibling wins over a parameter", http.MethodGet, "/users/directory", http.StatusOK, "user-directory", ""},
		{"a route for any method matches POST", http.MethodPost, "/healthz", http.StatusOK, "healthz", ""},
		{"an escaped slash stays inside one parameter", http.MethodGet, "/maps/a%2Fb", http.StatusOK, "maps-get", "a/b||"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Errorf("%s %s: status = %d, want %d", tt.method, tt.path, rec.Code, tt.wantStatus)
			}

			if got := rec.Header().Get("X-Matched"); got != tt.wantMatch {
				t.Errorf("%s %s: matched handler = %q, want %q", tt.method, tt.path, got, tt.wantMatch)
			}

			if tt.wantPathValues != "" {
				if got := rec.Header().Get("X-Path-Values"); got != tt.wantPathValues {
					t.Errorf("%s %s: path values = %q, want %q", tt.method, tt.path, got, tt.wantPathValues)
				}
			}
		})
	}
}

// TestTileOrSPAAnswersOKWithoutWriteHeader guards against Gin's NoRoute
// preset: a handler that only sets headers must still answer 200, not 404.
func TestTileOrSPAAnswersOKWithoutWriteHeader(t *testing.T) {
	t.Parallel()

	engine := newEngine()
	engine.NoRoute(tileOrSPA(http.NotFoundHandler(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Matched", spaMatch)
	})))

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ui", nil))

	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("GET /ui = %d with body %q, want 200 with an empty body", rec.Code, rec.Body.String())
	}
}
